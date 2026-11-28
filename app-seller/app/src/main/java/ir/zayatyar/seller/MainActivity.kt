package ir.zayatyar.seller

import android.app.Activity
import android.app.AlertDialog
import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.WebView
import android.widget.*
import org.json.JSONObject
import java.io.BufferedReader
import java.io.InputStreamReader
import java.net.HttpURLConnection
import java.net.URL
import kotlin.concurrent.thread

// ضایعات‌یار — اپ فروشنده ضایعات‌یار
// ROLE_BUYER = false

const val ROLE_BUYER = false
val CREAM = Color.rgb(246, 243, 234)
val GREEN = Color.rgb(46, 125, 50)
val GREEN_D = Color.rgb(27, 94, 32)
val INK = Color.rgb(33, 37, 32)
val MUTED = Color.rgb(110, 118, 108)
val CARD = Color.WHITE

fun faNum(s: String): String {
    val fa = charArrayOf('۰', '۱', '۲', '۳', '۴', '۵', '۶', '۷', '۸', '۹')
    val sb = StringBuilder()
    for (c in s) sb.append(if (c in '0'..'9') fa[c - '0'] else c)
    return sb.toString()
}
fun faMoney(v: Long): String = faNum(String.format("%,d", v))
fun faKg(v: Double): String = faNum(if (v == v.toLong().toDouble()) v.toLong().toString() else v.toString())

object Session {
    var token: String = ""
    var server: String = "http://10.0.2.2:8090"
    var userId: String = ""
    var userName: String = ""
    var userPhone: String = ""
    var vehicle: String = ""
    fun load(c: Context) {
        val p = c.getSharedPreferences("zayatyar", Context.MODE_PRIVATE)
        token = p.getString("token", "") ?: ""
        server = p.getString("server", server) ?: server
        userId = p.getString("user_id", "") ?: ""
        userName = p.getString("user_name", "") ?: ""
    }
    fun save(c: Context) {
        c.getSharedPreferences("zayatyar", Context.MODE_PRIVATE).edit()
            .putString("token", token).putString("server", server)
            .putString("user_id", userId).putString("user_name", userName).apply()
    }
    fun clear(c: Context) {
        token = ""; userId = ""; userName = ""
        c.getSharedPreferences("zayatyar", Context.MODE_PRIVATE).edit().clear()
            .putString("server", server).apply()
    }
}

object Api {
    private val main = Handler(Looper.getMainLooper())
    fun call(method: String, path: String, body: JSONObject?, cb: (Int, JSONObject) -> Unit) {
        thread {
            var code = 0
            var out = JSONObject()
            try {
                val conn = URL(Session.server.trimEnd('/') + path).openConnection() as HttpURLConnection
                conn.requestMethod = method
                conn.connectTimeout = 8000; conn.readTimeout = 8000
                if (Session.token.isNotEmpty()) conn.setRequestProperty("Authorization", "Bearer " + Session.token)
                if (body != null) {
                    conn.doOutput = true
                    conn.setRequestProperty("Content-Type", "application/json")
                    conn.outputStream.write(body.toString().toByteArray(Charsets.UTF_8))
                }
                code = conn.responseCode
                val stream = if (code in 200..299) conn.inputStream else conn.errorStream
                if (stream != null) {
                    val txt = BufferedReader(InputStreamReader(stream, Charsets.UTF_8)).readText()
                    if (txt.isNotBlank()) out = JSONObject(txt)
                }
            } catch (e: Exception) {
                out = JSONObject().put("error", "خطا در اتصال به سرور: " + (e.message ?: ""))
            }
            val c = code; val o = out
            main.post { cb(c, o) }
        }
    }
    fun get(path: String, cb: (Int, JSONObject) -> Unit) = call("GET", path, null, cb)
    fun post(path: String, body: JSONObject, cb: (Int, JSONObject) -> Unit) = call("POST", path, body, cb)
}

data class Listing(
    val id: String, val sellerId: String, val sellerName: String, val type: String, val typeFa: String,
    val title: String, val weight: Double, val desc: String, val lat: Double, val lng: Double,
    val address: String, val status: String, val bids: Int, val highest: Long,
    val distance: Double?, val sellerPhone: String, val buyerPhone: String
)

fun parseListing(o: JSONObject) = Listing(
    o.optString("id"), o.optString("seller_id"), o.optString("seller_name"),
    o.optString("type"), o.optString("type_name_fa", o.optString("type")),
    o.optString("title"), o.optDouble("weight_kg"), o.optString("description"),
    o.optDouble("lat"), o.optDouble("lng"), o.optString("address"),
    o.optString("status"), o.optInt("bids_count"), o.optLong("highest_bid_per_kg"),
    if (o.has("distance_km") && !o.isNull("distance_km")) o.optDouble("distance_km") else null,
    o.optString("seller_phone"), o.optString("buyer_phone")
)

fun statusFa(s: String) = when (s) {
    "open" -> "باز"; "assigned" -> "واگذار شده"; "completed" -> "تکمیل شده"
    "cancelled" -> "لغو شده"; "pending" -> "در انتظار"; "accepted" -> "پذیرفته شده"
    "rejected" -> "رد شده"; else -> s
}

class MainActivity : Activity() {
    private lateinit var content: FrameLayout
    private lateinit var navBar: LinearLayout
    private var listings: List<Listing> = emptyList()
    private var scrapTypes: List<Pair<String, String>> = listOf(
        "cardboard" to "کارتن", "iron" to "آهن", "plastic" to "پلاستیک", "paper" to "کاغذ",
        "copper" to "مس", "aluminum" to "آلومینیوم", "glass" to "شیشه", "battery" to "باتری",
        "ewaste" to "ضایعات الکترونیکی", "metal_mixed" to "فلزات مخلوط"
    )
    private var pickedLat = 35.7219
    private var pickedLng = 51.4036
    private var pickedType = "cardboard"
    private var filterType = ""

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Session.load(this)
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL; setBackgroundColor(CREAM)
            layoutDirection = View.LAYOUT_DIRECTION_RTL
        }
        content = FrameLayout(this)
        root.addView(content, LinearLayout.LayoutParams(-1, 0, 1f))
        navBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL; setBackgroundColor(CARD)
            layoutDirection = View.LAYOUT_DIRECTION_RTL
            setPadding(8, 8, 8, 8)
        }
        root.addView(navBar, LinearLayout.LayoutParams(-1, -2))
        setContentView(root)
        if (Session.token.isEmpty()) showLogin() else showMain(0)
    }

    // ---------- UI helpers ----------
    fun tv(text: String, size: Float = 15f, color: Int = INK, bold: Boolean = false): TextView =
        TextView(this).apply {
            this.text = text; textSize = size; setTextColor(color)
            gravity = Gravity.RIGHT; layoutDirection = View.LAYOUT_DIRECTION_RTL
            if (bold) setTypeface(typeface, android.graphics.Typeface.BOLD)
        }

    fun card(): LinearLayout {
        val bg = GradientDrawable().apply { setColor(CARD); cornerRadius = 36f }
        return LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL; background = bg
            setPadding(28, 22, 28, 22); layoutDirection = View.LAYOUT_DIRECTION_RTL
            val lp = LinearLayout.LayoutParams(-1, -2); lp.setMargins(0, 10, 0, 10)
            layoutParams = lp
        }
    }

    fun btn(text: String, primary: Boolean = true, onClick: () -> Unit): Button = Button(this).apply {
        this.text = text; textSize = 15f
        val bg = GradientDrawable().apply {
            setColor(if (primary) GREEN else Color.rgb(232, 236, 224)); cornerRadius = 28f
        }
        background = bg; setTextColor(if (primary) Color.WHITE else GREEN_D)
        setOnClickListener { onClick() }
        layoutParams = LinearLayout.LayoutParams(-1, -2).apply { setMargins(0, 8, 0, 8) }
    }

    fun input(hint: String, text: String = "", numeric: Boolean = false): EditText = EditText(this).apply {
        this.hint = hint; setText(text); textSize = 15f; gravity = Gravity.RIGHT
        layoutDirection = View.LAYOUT_DIRECTION_RTL
        if (numeric) inputType = android.text.InputType.TYPE_CLASS_NUMBER or android.text.InputType.TYPE_NUMBER_FLAG_DECIMAL
        layoutParams = LinearLayout.LayoutParams(-1, -2).apply { setMargins(0, 6, 0, 6) }
    }

    fun scrollOf(inner: View): ScrollView = ScrollView(this).apply {
        layoutDirection = View.LAYOUT_DIRECTION_RTL; addView(inner)
    }

    fun page(title: String): LinearLayout {
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL; setPadding(30, 26, 30, 26)
            layoutDirection = View.LAYOUT_DIRECTION_RTL
        }
        col.addView(tv(title, 22f, GREEN_D, true))
        return col
    }

    fun toast(s: String) = Toast.makeText(this, s, Toast.LENGTH_LONG).show()

    fun errOf(o: JSONObject) = o.optString("error", "خطای نامشخص")

    // ---------- navigation ----------
    fun showMain(tab: Int) {
        navBar.removeAllViews()
        val tabs = if (ROLE_BUYER)
            listOf("خانه", "نقشه", "پیشنهادهای من", "اشتراک", "پروفایل")
        else
            listOf("خانه", "نقشه", "＋ ثبت", "پیشنهادها", "پروفایل")
        tabs.forEachIndexed { i, label ->
            val b = Button(this).apply {
                text = label; textSize = 12.5f
                setTextColor(if (i == tab) Color.WHITE else MUTED)
                val bg = GradientDrawable().apply {
                    setColor(if (i == tab) GREEN else Color.TRANSPARENT); cornerRadius = 30f
                }
                background = bg
                setOnClickListener { showMain(i) }
            }
            navBar.addView(b, LinearLayout.LayoutParams(0, -2, 1f))
        }
        navBar.visibility = View.VISIBLE
        when (tab) {
            0 -> showHome()
            1 -> showMap()
            2 -> if (ROLE_BUYER) showMyBids() else showCreate()
            3 -> if (ROLE_BUYER) showSubscription() else showOffers()
            4 -> showProfile()
        }
    }

    fun setContent(v: View) { content.removeAllViews(); content.addView(v) }

    // ---------- auth ----------
    fun showLogin() {
        navBar.visibility = View.GONE
        val col = page("ضایعات‌یار ♻️")
        col.addView(tv(if (ROLE_BUYER) "اپ خریدار (راننده)" else "اپ فروشنده", 16f, MUTED))
        val email = input("ایمیل"); email.setText(if (ROLE_BUYER) "buyer@example.com" else "sara@example.com")
        val pass = input("رمز عبور"); pass.setText("Password1!")
        pass.inputType = android.text.InputType.TYPE_CLASS_TEXT or android.text.InputType.TYPE_TEXT_VARIATION_PASSWORD
        val name = input("نام و نام خانوادگی")
        val phone = input("شماره موبایل", "", true)
        col.addView(email); col.addView(pass); col.addView(name); col.addView(phone)
        col.addView(btn("ورود") {
            Api.post("/api/v1/auth/login", JSONObject().put("email", email.text.toString().trim()).put("password", pass.text.toString())) { code, o ->
                if (code == 200) {
                    Session.token = o.optString("token")
                    val u = o.optJSONObject("user"); Session.userId = u?.optString("id") ?: ""; Session.userName = u?.optString("name") ?: ""
                    Session.save(this); toast("خوش آمدید 🌿"); showMain(0)
                } else toast(errOf(o))
            }
        })
        col.addView(btn("ثبت‌نام", false) {
            val body = JSONObject().put("name", name.text.toString()).put("email", email.text.toString().trim())
                .put("password", pass.text.toString()).put("phone", phone.text.toString())
                .put("role", if (ROLE_BUYER) "buyer" else "seller")
            Api.post("/api/v1/auth/register", body) { code, o ->
                if (code == 201) {
                    Session.token = o.optString("token")
                    val u = o.optJSONObject("user"); Session.userId = u?.optString("id") ?: ""; Session.userName = u?.optString("name") ?: ""
                    Session.save(this); toast("حساب ساخته شد 🌿"); showMain(0)
                } else toast(errOf(o))
            }
        })
        col.addView(tv("بدون کارمزد برای فروشنده — معامله نقدی و حضوری", 13f, MUTED))
        setContent(scrollOf(col))
    }

    // ---------- data ----------
    fun loadListings(query: String, cb: () -> Unit) {
        Api.get("/api/v1/listings?$query") { code, o ->
            if (code == 200) {
                val arr = o.optJSONArray("listings"); val out = mutableListOf<Listing>()
                if (arr != null) for (i in 0 until arr.length()) out.add(parseListing(arr.getJSONObject(i)))
                listings = out
            }
            cb()
        }
    }

    fun listingCard(l: Listing, withBid: Boolean): LinearLayout {
        val c = card()
        c.addView(tv("${l.typeFa} — ${l.title}", 16f, INK, true))
        c.addView(tv("وزن تقریبی: ${faKg(l.weight)} کیلوگرم", 14f))
        c.addView(tv("📍 ${l.address}", 13f, MUTED))
        if (l.distance != null) c.addView(tv("فاصله: ${faNum(String.format("%.1f", l.distance))} کیلومتر", 13f, MUTED))
        c.addView(tv("وضعیت: ${statusFa(l.status)}" + if (l.bids > 0) " • ${faNum(l.bids.toString())} پیشنهاد" else "", 13f, GREEN_D))
        if (l.highest > 0) c.addView(tv("بالاترین پیشنهاد: ${faMoney(l.highest)} تومان/کیلو", 14f, GREEN_D, true))
        if (l.desc.isNotEmpty()) c.addView(tv(l.desc, 13f, MUTED))
        if (withBid && l.status == "open") {
            c.addView(btn("پیشنهاد قیمت 💰") { bidDialog(l) })
        }
        return c
    }

    fun bidDialog(l: Listing) {
        val price = input("قیمت هر کیلو (تومان)", "", true)
        val wrap = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL; setPadding(40, 10, 40, 0); addView(price) }
        AlertDialog.Builder(this).setTitle("پیشنهاد برای ${l.typeFa}")
            .setMessage("وزن: ${faKg(l.weight)} کیلو — مجموع تقریبی خودکار حساب می‌شود")
            .setView(wrap)
            .setPositiveButton("ثبت پیشنهاد") { _, _ ->
                val p = price.text.toString().toLongOrNull() ?: 0
                if (p <= 0) { toast("قیمت معتبر وارد کنید"); return@setPositiveButton }
                Api.post("/api/v1/listings/${l.id}/bids", JSONObject().put("price_per_kg", p)) { code, o ->
                    if (code == 201) { toast("پیشنهاد ثبت شد: ${faMoney(p)} تومان/کیلو، مجموع ${faMoney(o.optJSONObject("bid")?.optLong("total_toman") ?: 0)} تومان"); showMain(0) }
                    else toast(errOf(o))
                }
            }
            .setNegativeButton("انصراف", null).show()
    }

    // ---------- tabs ----------
    fun showHome() {
        val col = page(if (ROLE_BUYER) "آگهی‌های نزدیک شما" else "آگهی‌های من")
        col.addView(tv("در حال بارگذاری…", 14f, MUTED))
        setContent(scrollOf(col))
        val q = if (ROLE_BUYER) "status=open&lat=35.7219&lng=51.4036&radius_km=25" else ""
        loadListings(q) {
            col.removeViews(1, col.childCount - 1)
            if (ROLE_BUYER) {
                // type filter chips
                val row = HorizontalScrollView(this)
                val chips = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL; layoutDirection = View.LAYOUT_DIRECTION_RTL }
                val all = listOf("" to "همه") + scrapTypes
                for ((slug, name) in all) {
                    val b = Button(this).apply {
                        text = name; textSize = 13f
                        setTextColor(if (filterType == slug) Color.WHITE else GREEN_D)
                        val bg = GradientDrawable().apply { setColor(if (filterType == slug) GREEN else Color.rgb(232, 236, 224)); cornerRadius = 26f }
                        background = bg
                        setOnClickListener { filterType = slug; showHome() }
                    }
                    chips.addView(b)
                }
                row.addView(chips); col.addView(row)
                val shown = listings.filter { filterType.isEmpty() || it.type == filterType }
                if (shown.isEmpty()) col.addView(tv("آگهی بازی پیدا نشد", 14f, MUTED))
                shown.forEach { col.addView(listingCard(it, true)) }
            } else {
                val mine = listings.filter { it.sellerId == Session.userId }
                col.addView(tv("${faNum(mine.size.toString())} آگهی ثبت کرده‌اید • بدون کارمزد", 14f, MUTED))
                if (mine.isEmpty()) col.addView(tv("هنوز آگهی ندارید — از تب «＋ ثبت» شروع کنید", 14f, MUTED))
                mine.forEach { col.addView(listingCard(it, false)) }
                col.addView(tv("آگهی‌های باز دیگران", 17f, GREEN_D, true))
                listings.filter { it.sellerId != Session.userId && it.status == "open" }.forEach { col.addView(listingCard(it, false)) }
            }
        }
    }

    fun mapHtml(items: List<Listing>): String {
        val markers = items.joinToString(",") {
            "{lat:${it.lat},lng:${it.lng},id:'${it.id}',t:'${it.typeFa} - ${it.title.replace("'", " ")} (${faKg(it.weight)} کیلو)'}"
        }
        return """<!DOCTYPE html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css"/>
<script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js"></script>
<style>html,body,#m{height:100%;margin:0}</style></head><body><div id="m"></div><script>
var m=L.map('m').setView([35.7219,51.4036],11);
L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png',{maxZoom:19}).addTo(m);
var pts=[$markers];
pts.forEach(function(p){L.marker([p.lat,p.lng]).addTo(m).bindPopup(p.t).on('click',function(){Android.onPin(p.id);});});
m.on('click',function(e){Android.onTap(e.latlng.lat,e.latlng.lng);});
</script></body></html>"""
    }

    inner class MapBridge {
        @JavascriptInterface fun onTap(lat: Double, lng: Double) {
            pickedLat = lat; pickedLng = lng
            runOnUiThread { toast("موقعیت انتخاب شد: ${faNum(String.format("%.4f", lat))}، ${faNum(String.format("%.4f", lng))}") }
        }
        @JavascriptInterface fun onPin(id: String) {
            runOnUiThread {
                val l = listings.firstOrNull { it.id == id } ?: return@runOnUiThread
                toast("${l.typeFa}: ${l.title}")
                if (ROLE_BUYER && l.status == "open") bidDialog(l)
            }
        }
    }

    fun showMap() {
        val col = page("نقشه ضایعات 🗺️")
        col.addView(tv("برای انتخاب موقعیت روی نقشه بزنید (در اپ فروشنده برای ثبت آگهی استفاده می‌شود). اگر نقشه بارگذاری نشد، از فهرست خانه استفاده کنید.", 13f, MUTED))
        val wv = WebView(this).apply {
            settings.javaScriptEnabled = true
            addJavascriptInterface(MapBridge(), "Android")
            layoutParams = LinearLayout.LayoutParams(-1, 900)
        }
        col.addView(wv)
        setContent(scrollOf(col))
        loadListings("status=open") { wv.loadDataWithBaseURL("https://openstreetmap.org", mapHtml(listings), "text/html", "UTF-8", null) }
    }

    // seller: create
    fun showCreate() {
        val col = page("ثبت ضایعات جدید")
        col.addView(tv("نوع ضایعات:", 15f, INK, true))
        val row = HorizontalScrollView(this)
        val chips = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL; layoutDirection = View.LAYOUT_DIRECTION_RTL }
        val chipBtns = mutableListOf<Button>()
        for ((slug, name) in scrapTypes) {
            val b = Button(this).apply {
                text = name; textSize = 13f
                setOnClickListener { pickedType = slug; chipBtns.forEach { it.setTextColor(GREEN_D) }; setTextColor(GREEN) }
            }
            chipBtns.add(b); chips.addView(b)
        }
        row.addView(chips); col.addView(row)
        val title = input("عنوان (اختیاری)")
        val weight = input("وزن تقریبی (کیلوگرم)", "", true)
        val desc = input("توضیحات")
        val address = input("نشانی", "تهران، ")
        val latIn = input("عرض جغرافیایی", pickedLat.toString(), true)
        val lngIn = input("طول جغرافیایی", pickedLng.toString(), true)
        col.addView(title); col.addView(weight); col.addView(desc); col.addView(address); col.addView(latIn); col.addView(lngIn)
        col.addView(tv("نکته: از تب نقشه روی محل بزنید تا مختصات خودکار پر شود.", 12f, MUTED))
        col.addView(btn("ثبت آگهی (بدون کارمزد) ✅") {
            val w = weight.text.toString().toDoubleOrNull() ?: 0.0
            if (w <= 0) { toast("وزن را وارد کنید"); return@btn }
            val body = JSONObject().put("type", pickedType).put("title", title.text.toString())
                .put("weight_kg", w).put("description", desc.text.toString())
                .put("address", address.text.toString())
                .put("lat", latIn.text.toString().toDoubleOrNull() ?: pickedLat)
                .put("lng", lngIn.text.toString().toDoubleOrNull() ?: pickedLng)
            Api.post("/api/v1/listings", body) { code, o ->
                if (code == 201) { toast("آگهی ثبت شد 🌿"); showMain(0) } else toast(errOf(o))
            }
        })
        setContent(scrollOf(col))
    }

    // seller: offers on my listings
    fun showOffers() {
        val col = page("پیشنهادهای خریداران")
        col.addView(tv("در حال بارگذاری…", 14f, MUTED))
        setContent(scrollOf(col))
        loadListings("") {
            col.removeViews(1, col.childCount - 1)
            val mine = listings.filter { it.sellerId == Session.userId && it.status != "cancelled" }
            if (mine.isEmpty()) { col.addView(tv("آگهی فعالی ندارید", 14f, MUTED)); return@loadListings }
            mine.forEach { l ->
                val c = card()
                c.addView(tv("${l.typeFa} — ${l.title}", 15f, INK, true))
                c.addView(tv("وضعیت: ${statusFa(l.status)} • وزن ${faKg(l.weight)} کیلو", 13f, MUTED))
                col.addView(c)
                if (l.status == "assigned" || l.status == "completed") {
                    if (l.buyerPhone.isNotEmpty()) c.addView(tv("📞 تلفن خریدار: ${faNum(l.buyerPhone)}", 15f, GREEN_D, true))
                    if (l.status == "assigned") c.addView(btn("تکمیل معامله 🤝") {
                        Api.post("/api/v1/listings/${l.id}/complete", JSONObject()) { code, o ->
                            if (code == 200) { toast("معامله تکمیل شد 🎉"); showOffers() } else toast(errOf(o))
                        }
                    })
                }
                Api.get("/api/v1/listings/${l.id}/bids") { code, o ->
                    val arr = o.optJSONArray("bids")
                    if (arr == null || arr.length() == 0) { c.addView(tv("هنوز پیشنهادی نیست", 13f, MUTED)); return@get }
                    for (i in 0 until arr.length()) {
                        val b = arr.getJSONObject(i)
                        val line = tv("${b.optString("buyer_name")}: ${faMoney(b.optLong("price_per_kg"))} تومان/کیلو — مجموع ${faMoney(b.optLong("total_toman"))} تومان (${statusFa(b.optString("status"))})", 14f)
                        c.addView(line)
                        if (l.status == "open" && b.optString("status") == "pending") {
                            c.addView(btn("قبول این پیشنهاد ✅", false) {
                                Api.post("/api/v1/listings/${l.id}/accept/${b.optString("id")}", JSONObject()) { ac, ao ->
                                    if (ac == 200) { toast("پذیرفته شد! تلفن خریدار: ${faNum(ao.optString("buyer_phone"))}"); showOffers() }
                                    else toast(errOf(ao))
                                }
                            })
                        }
                    }
                }
            }
        }
    }

    // buyer: my bids
    fun showMyBids() {
        val col = page("پیشنهادهای من")
        col.addView(tv("در حال بارگذاری…", 14f, MUTED))
        setContent(scrollOf(col))
        Api.get("/api/v1/my/bids") { code, o ->
            col.removeViews(1, col.childCount - 1)
            val arr = o.optJSONArray("items")
            if (arr == null || arr.length() == 0) { col.addView(tv("هنوز پیشنهادی نداده‌اید", 14f, MUTED)); return@get }
            for (i in 0 until arr.length()) {
                val item = arr.getJSONObject(i); val b = item.optJSONObject("bid") ?: continue
                val lo = item.optJSONObject("listing"); val l = if (lo != null) parseListing(lo) else null
                val c = card()
                c.addView(tv(l?.title ?: b.optString("listing_id"), 15f, INK, true))
                c.addView(tv("پیشنهاد شما: ${faMoney(b.optLong("price_per_kg"))} تومان/کیلو — مجموع ${faMoney(b.optLong("total_toman"))} تومان", 14f))
                c.addView(tv("وضعیت پیشنهاد: ${statusFa(b.optString("status"))}" + (l?.let { " • آگهی: ${statusFa(it.status)}" } ?: ""), 13f, GREEN_D))
                if (b.optString("status") == "accepted" && l != null && l.sellerPhone.isNotEmpty()) {
                    c.addView(tv("🎉 شما برنده‌اید! 📞 تلفن فروشنده: ${faNum(l.sellerPhone)}", 15f, GREEN_D, true))
                }
                col.addView(c)
            }
        }
    }

    // buyer: subscription
    fun showSubscription() {
        val col = page("اشتراک خریدار 🚚")
        val status = tv("در حال بارگذاری…", 15f, MUTED)
        col.addView(status)
        col.addView(tv("هزینه اشتراک ماهانه: ${faMoney(1000000)} تومان", 17f, INK, true))
        col.addView(tv("بدون اشتراک فعال، ثبت پیشنهاد قیمت ممکن نیست. فروشندگان هیچ کارمزدی نمی‌دهند.", 13f, MUTED))
        col.addView(btn("پرداخت آزمایشی و فعال‌سازی ۳۰ روزه 💳") {
            Api.post("/api/v1/subscription/pay-mock", JSONObject()) { code, o ->
                if (code == 200) { toast(o.optString("message", "فعال شد")); showSubscription() } else toast(errOf(o))
            }
        })
        setContent(scrollOf(col))
        Api.get("/api/v1/subscription") { code, o ->
            val s = o.optJSONObject("subscription") ?: return@get
            val active = s.optBoolean("active")
            val exp = s.optString("expires_at")
            status.text = if (active) "✅ اشتراک فعال است" else "⛔ اشتراک فعال نیست"
            if (exp.isNotEmpty()) status.text = status.text.toString() + "\nانقضا: " + faNum(exp.substring(0, minOf(10, exp.length)))
        }
    }

    fun showProfile() {
        val col = page("پروفایل")
        val info = tv("در حال بارگذاری…", 14f, MUTED)
        col.addView(info)
        Api.get("/api/v1/me") { code, o ->
            val u = o.optJSONObject("user") ?: return@get
            var t = "نام: ${u.optString("name")}\nایمیل: ${u.optString("email")}\nموبایل: ${faNum(u.optString("phone"))}\nنقش: ${if (u.optString("role") == "buyer") "خریدار (راننده)" else "فروشنده"}"
            if (u.optString("vehicle").isNotEmpty()) t += "\nخودرو: ${u.optString("vehicle")}"
            if (ROLE_BUYER) t += "\nاشتراک: " + if (u.optBoolean("subscription_active")) "فعال ✅" else "غیرفعال ⛔"
            info.text = t
        }
        val serverIn = input("نشانی سرور", Session.server)
        col.addView(serverIn)
        col.addView(btn("ذخیره نشانی سرور", false) {
            Session.server = serverIn.text.toString().trim(); Session.save(this); toast("ذخیره شد")
        })
        col.addView(btn("خروج از حساب", false) { Session.clear(this); showLogin() })
        col.addView(tv("ضایعات‌یار — خرید و فروش ضایعات و بازیافت، بدون کارمزد 🌿", 12f, MUTED))
        setContent(scrollOf(col))
    }
}
