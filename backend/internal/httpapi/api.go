package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/saleh/scrap-platform/backend/internal/store"
)

var jwtSecret = []byte("zayatyar-demo-secret-change-in-production")

type API struct {
	S *store.Store
}

func New(s *store.Store) *API { return &API{S: s} }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, 400, "بدنه درخواست نامعتبر است")
		return false
	}
	return true
}

// --- minimal HS256 JWT (stdlib only) ---

func signJWT(userID, role string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, _ := json.Marshal(map[string]any{
		"sub": userID, "role": role,
		"exp": time.Now().Add(7 * 24 * time.Hour).Unix(),
	})
	p := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, jwtSecret)
	mac.Write([]byte(header + "." + p))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return header + "." + p + "." + sig
}

func (a *API) authUser(r *http.Request) *store.User {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil
	}
	parts := strings.Split(strings.TrimPrefix(h, "Bearer "), ".")
	if len(parts) != 3 {
		return nil
	}
	mac := hmac.New(sha256.New, jwtSecret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal([]byte(base64.RawURLEncoding.EncodeToString(mac.Sum(nil))), []byte(parts[2])) {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims struct {
		Sub string `json:"sub"`
		Exp int64  `json:"exp"`
	}
	if json.Unmarshal(raw, &claims) != nil || claims.Exp < time.Now().Unix() {
		return nil
	}
	return a.S.UserByID(claims.Sub)
}

func (a *API) requireAuth(w http.ResponseWriter, r *http.Request) *store.User {
	u := a.authUser(r)
	if u == nil {
		writeErr(w, 401, "ابتدا وارد شوید")
		return nil
	}
	return u
}

func userView(u *store.User, s *store.Store) map[string]any {
	v := map[string]any{
		"id": u.ID, "name": u.Name, "email": u.Email, "phone": u.Phone,
		"role": u.Role, "vehicle": u.Vehicle, "created_at": u.CreatedAt,
		"subscription_active": s.SubscriptionActive(u),
	}
	if u.SubExpiresAt != nil {
		v["subscription_expires_at"] = *u.SubExpiresAt
	}
	return v
}

func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "service": "ضایعات‌یار"})
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"name": "ضایعات‌یار API", "version": "1.0", "commission": 0})
	})
	mux.HandleFunc("POST /api/v1/auth/register", a.register)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("GET /api/v1/me", a.me)
	mux.HandleFunc("GET /api/v1/scrap-types", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"types": store.ScrapTypes})
	})
	mux.HandleFunc("POST /api/v1/listings", a.createListing)
	mux.HandleFunc("GET /api/v1/listings", a.listListings)
	mux.HandleFunc("GET /api/v1/listings/{id}", a.getListing)
	mux.HandleFunc("POST /api/v1/listings/{id}/bids", a.createBid)
	mux.HandleFunc("GET /api/v1/listings/{id}/bids", a.listBids)
	mux.HandleFunc("POST /api/v1/listings/{id}/accept/{bid_id}", a.acceptBid)
	mux.HandleFunc("POST /api/v1/listings/{id}/complete", a.complete)
	mux.HandleFunc("POST /api/v1/listings/{id}/cancel", a.cancel)
	mux.HandleFunc("GET /api/v1/my/bids", a.myBids)
	mux.HandleFunc("GET /api/v1/subscription", a.getSubscription)
	mux.HandleFunc("POST /api/v1/subscription/pay-mock", a.payMock)
	return mux
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
		Phone    string `json:"phone"`
		Vehicle  string `json:"vehicle"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Role != "seller" && in.Role != "buyer" {
		writeErr(w, 422, "نقش باید seller یا buyer باشد")
		return
	}
	if in.Email == "" || len(in.Password) < 6 || in.Name == "" {
		writeErr(w, 422, "نام، ایمیل و رمز عبور (حداقل ۶ حرف) الزامی است")
		return
	}
	u, err := a.S.CreateUser(in.Name, in.Email, in.Password, in.Role, in.Phone, in.Vehicle)
	if errors.Is(err, store.ErrEmailTaken) {
		writeErr(w, 409, "این ایمیل قبلاً ثبت شده است")
		return
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"token": signJWT(u.ID, u.Role), "user": userView(u, a.S)})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := a.S.Authenticate(in.Email, in.Password)
	if err != nil {
		writeErr(w, 401, "ایمیل یا رمز عبور اشتباه است")
		return
	}
	writeJSON(w, 200, map[string]any{"token": signJWT(u.ID, u.Role), "user": userView(u, a.S)})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	writeJSON(w, 200, map[string]any{"user": userView(u, a.S)})
}

// enrichListing adds type name and, for assigned/completed listings, the
// other party's phone when the requester is a party to the deal.
func (a *API) enrichListing(l *store.Listing, viewer *store.User) map[string]any {
	raw, _ := json.Marshal(l)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["type_name_fa"] = store.ScrapTypeName(l.Type)
	if viewer != nil && (l.Status == "assigned" || l.Status == "completed") {
		if viewer.ID == l.SellerID {
			if winner := a.S.UserByID(l.AssignedBuyer); winner != nil {
				m["buyer_phone"] = winner.Phone
				m["buyer_name"] = winner.Name
			}
		}
		if viewer.ID == l.AssignedBuyer {
			if seller := a.S.UserByID(l.SellerID); seller != nil {
				m["seller_phone"] = seller.Phone
			}
		}
	}
	return m
}

func (a *API) createListing(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	if u.Role != "seller" {
		writeErr(w, 403, "فقط فروشنده می‌تواند آگهی ثبت کند")
		return
	}
	var in struct {
		Type        string  `json:"type"`
		Title       string  `json:"title"`
		WeightKg    float64 `json:"weight_kg"`
		Description string  `json:"description"`
		Lat         float64 `json:"lat"`
		Lng         float64 `json:"lng"`
		Address     string  `json:"address"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !store.ValidScrapType(in.Type) {
		writeErr(w, 422, "نوع ضایعات نامعتبر است")
		return
	}
	if in.WeightKg <= 0 {
		writeErr(w, 422, "وزن باید بیشتر از صفر باشد")
		return
	}
	if in.Title == "" {
		in.Title = store.ScrapTypeName(in.Type)
	}
	l := a.S.CreateListing(u, in.Type, in.Title, in.WeightKg, in.Description, in.Lat, in.Lng, in.Address)
	writeJSON(w, 201, map[string]any{"listing": a.enrichListing(l, u)})
}

func (a *API) listListings(w http.ResponseWriter, r *http.Request) {
	viewer := a.authUser(r)
	q := r.URL.Query()
	var lat, lng *float64
	if v := q.Get("lat"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			lat = &f
		}
	}
	if v := q.Get("lng"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			lng = &f
		}
	}
	radius := 0.0
	if v := q.Get("radius_km"); v != "" {
		radius, _ = strconv.ParseFloat(v, 64)
	}
	items := a.S.ListListings(q.Get("type"), q.Get("status"), lat, lng, radius)
	out := []map[string]any{}
	for _, l := range items {
		out = append(out, a.enrichListing(l, viewer))
	}
	writeJSON(w, 200, map[string]any{"listings": out, "count": len(out)})
}

func (a *API) getListing(w http.ResponseWriter, r *http.Request) {
	l := a.S.GetListing(r.PathValue("id"))
	if l == nil {
		writeErr(w, 404, "آگهی پیدا نشد")
		return
	}
	writeJSON(w, 200, map[string]any{"listing": a.enrichListing(l, a.authUser(r))})
}

func (a *API) createBid(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	if u.Role != "buyer" {
		writeErr(w, 403, "فقط خریدار می‌تواند پیشنهاد قیمت بدهد")
		return
	}
	if !a.S.SubscriptionActive(u) {
		writeErr(w, 402, "اشتراک شما فعال نیست؛ برای پیشنهاد قیمت ابتدا اشتراک ماهانه (۱٬۰۰۰٬۰۰۰ تومان) را فعال کنید")
		return
	}
	var in struct {
		PricePerKg int64 `json:"price_per_kg"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.PricePerKg <= 0 {
		writeErr(w, 422, "قیمت هر کیلو باید بیشتر از صفر باشد")
		return
	}
	b, err := a.S.CreateBid(u, r.PathValue("id"), in.PricePerKg)
	if errors.Is(err, store.ErrSubInactive) {
		writeErr(w, 402, "اشتراک شما فعال نیست")
		return
	}
	if errors.Is(err, store.ErrNotOpen) {
		writeErr(w, 409, "این آگهی دیگر باز نیست")
		return
	}
	if err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"bid": b})
}

func (a *API) listBids(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	l := a.S.GetListing(r.PathValue("id"))
	if l == nil {
		writeErr(w, 404, "آگهی پیدا نشد")
		return
	}
	all := a.S.BidsForListing(l.ID)
	out := []*store.Bid{}
	for _, b := range all {
		if u.Role == "seller" && l.SellerID == u.ID {
			out = append(out, b)
		} else if u.Role == "buyer" && b.BuyerID == u.ID {
			out = append(out, b)
		}
	}
	if out == nil {
		out = []*store.Bid{}
	}
	writeJSON(w, 200, map[string]any{"bids": out})
}

func (a *API) acceptBid(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	_, b, err := a.S.AcceptBid(u.ID, r.PathValue("id"), r.PathValue("bid_id"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	l := a.S.GetListing(r.PathValue("id"))
	winner := a.S.UserByID(b.BuyerID)
	resp := map[string]any{"listing": a.enrichListing(l, u), "bid": b}
	if winner != nil {
		resp["buyer_phone"] = winner.Phone
		resp["buyer_name"] = winner.Name
	}
	writeJSON(w, 200, resp)
}

func (a *API) complete(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	l, err := a.S.SetStatus(u.ID, r.PathValue("id"), "completed")
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"listing": a.enrichListing(l, u)})
}

func (a *API) cancel(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	l, err := a.S.SetStatus(u.ID, r.PathValue("id"), "cancelled")
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"listing": a.enrichListing(l, u)})
}

func (a *API) myBids(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	if u.Role != "buyer" {
		writeErr(w, 403, "فقط خریدار")
		return
	}
	out := []map[string]any{}
	for _, b := range a.S.BidsForBuyer(u.ID) {
		m := map[string]any{"bid": b}
		if l := a.S.GetListing(b.ListingID); l != nil {
			m["listing"] = a.enrichListing(l, u)
		}
		out = append(out, m)
	}
	writeJSON(w, 200, map[string]any{"items": out})
}

func subView(a *API, u *store.User) map[string]any {
	v := map[string]any{
		"active":      a.S.SubscriptionActive(u),
		"price_toman": store.SubscriptionPriceToman,
		"period_days": 30,
	}
	if u.SubExpiresAt != nil {
		v["expires_at"] = *u.SubExpiresAt
	}
	return v
}

func (a *API) getSubscription(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	if u.Role != "buyer" {
		writeErr(w, 403, "اشتراک فقط برای خریداران است")
		return
	}
	writeJSON(w, 200, map[string]any{"subscription": subView(a, u)})
}

func (a *API) payMock(w http.ResponseWriter, r *http.Request) {
	u := a.requireAuth(w, r)
	if u == nil {
		return
	}
	if u.Role != "buyer" {
		writeErr(w, 403, "اشتراک فقط برای خریداران است")
		return
	}
	updated, p, err := a.S.PaySubscriptionMock(u.ID)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"subscription": subView(a, updated),
		"payment":      p,
		"message":      "پرداخت آزمایشی موفق؛ اشتراک ۳۰ روز فعال شد",
	})
}
