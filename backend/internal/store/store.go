package store

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

type User struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	Phone        string     `json:"phone"`
	Role         string     `json:"role"`              // seller | buyer
	Vehicle      string     `json:"vehicle,omitempty"` // buyer truck info
	PassHash     string     `json:"-"`
	PassSalt     string     `json:"-"`
	SubExpiresAt *time.Time `json:"subscription_expires_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

type Listing struct {
	ID              string    `json:"id"`
	SellerID        string    `json:"seller_id"`
	SellerName      string    `json:"seller_name"`
	Type            string    `json:"type"`
	Title           string    `json:"title"`
	WeightKg        float64   `json:"weight_kg"`
	Description     string    `json:"description"`
	Lat             float64   `json:"lat"`
	Lng             float64   `json:"lng"`
	Address         string    `json:"address"`
	Status          string    `json:"status"` // open | assigned | completed | cancelled
	AssignedBidID   string    `json:"assigned_bid_id,omitempty"`
	AssignedBuyer   string    `json:"assigned_buyer_id,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	BidsCount       int       `json:"bids_count"`
	HighestBidPerKg int64     `json:"highest_bid_per_kg"`
	DistanceKm      *float64  `json:"distance_km,omitempty"`
	// Phones are only filled by the API layer after acceptance, for the parties.
	SellerPhone string `json:"seller_phone,omitempty"`
	BuyerPhone  string `json:"buyer_phone,omitempty"`
}

type Bid struct {
	ID         string    `json:"id"`
	ListingID  string    `json:"listing_id"`
	BuyerID    string    `json:"buyer_id"`
	BuyerName  string    `json:"buyer_name"`
	PricePerKg int64     `json:"price_per_kg"` // toman
	TotalToman int64     `json:"total_toman"`
	Status     string    `json:"status"` // pending | accepted | rejected
	CreatedAt  time.Time `json:"created_at"`
}

type Payment struct {
	ID        string    `json:"id"`
	BuyerID   string    `json:"buyer_id"`
	Amount    int64     `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
}

type ScrapType struct {
	Slug string `json:"slug"`
	Name string `json:"name_fa"`
	Icon string `json:"icon"`
}

var ScrapTypes = []ScrapType{
	{"cardboard", "کارتن", "📦"},
	{"iron", "آهن", "🔩"},
	{"plastic", "پلاستیک", "♻️"},
	{"paper", "کاغذ", "📄"},
	{"copper", "مس", "🧲"},
	{"aluminum", "آلومینیوم", "🥫"},
	{"glass", "شیشه", "🍾"},
	{"battery", "باتری", "🔋"},
	{"ewaste", "ضایعات الکترونیکی", "💻"},
	{"metal_mixed", "فلزات مخلوط", "⚙️"},
}

func ScrapTypeName(slug string) string {
	for _, t := range ScrapTypes {
		if t.Slug == slug {
			return t.Name
		}
	}
	return slug
}

func ValidScrapType(slug string) bool {
	for _, t := range ScrapTypes {
		if t.Slug == slug {
			return true
		}
	}
	return false
}

const SubscriptionPriceToman = 1000000

type Store struct {
	mu       sync.Mutex
	seq      int
	users    map[string]*User
	byEmail  map[string]string
	listings map[string]*Listing
	bids     map[string]*Bid
	payments []*Payment
}

func New() *Store {
	return &Store{
		users:    map[string]*User{},
		byEmail:  map[string]string{},
		listings: map[string]*Listing{},
		bids:     map[string]*Bid{},
	}
}

func (s *Store) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s_%d", prefix, s.seq)
}

func HashPassword(password, salt string) string {
	h := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(h[:])
}

func newSalt() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var ErrEmailTaken = errors.New("email already registered")
var ErrBadCredentials = errors.New("invalid email or password")

func (s *Store) CreateUser(name, email, password, role, phone, vehicle string) (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	email = strings.ToLower(strings.TrimSpace(email))
	if _, ok := s.byEmail[email]; ok {
		return nil, ErrEmailTaken
	}
	salt := newSalt()
	u := &User{
		ID: s.nextID("usr"), Name: name, Email: email, Phone: phone, Role: role,
		Vehicle: vehicle, PassSalt: salt, PassHash: HashPassword(password, salt),
		CreatedAt: time.Now().UTC(),
	}
	s.users[u.ID] = u
	s.byEmail[email] = u.ID
	return u, nil
}

func (s *Store) Authenticate(email, password string) (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, ErrBadCredentials
	}
	u := s.users[id]
	if subtle.ConstantTimeCompare([]byte(u.PassHash), []byte(HashPassword(password, u.PassSalt))) != 1 {
		return nil, ErrBadCredentials
	}
	return u, nil
}

func (s *Store) UserByID(id string) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.users[id]
}

func (s *Store) SubscriptionActive(u *User) bool {
	return u != nil && u.SubExpiresAt != nil && u.SubExpiresAt.After(time.Now().UTC())
}

func (s *Store) PaySubscriptionMock(buyerID string) (*User, *Payment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.users[buyerID]
	if u == nil || u.Role != "buyer" {
		return nil, nil, errors.New("buyer not found")
	}
	base := time.Now().UTC()
	if u.SubExpiresAt != nil && u.SubExpiresAt.After(base) {
		base = *u.SubExpiresAt
	}
	exp := base.AddDate(0, 0, 30)
	u.SubExpiresAt = &exp
	p := &Payment{ID: s.nextID("pay"), BuyerID: buyerID, Amount: SubscriptionPriceToman, CreatedAt: time.Now().UTC()}
	s.payments = append(s.payments, p)
	return u, p, nil
}

func (s *Store) CreateListing(seller *User, typ, title string, weight float64, desc string, lat, lng float64, address string) *Listing {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := &Listing{
		ID: s.nextID("lst"), SellerID: seller.ID, SellerName: seller.Name,
		Type: typ, Title: title, WeightKg: weight, Description: desc,
		Lat: lat, Lng: lng, Address: address, Status: "open",
		CreatedAt: time.Now().UTC(),
	}
	s.listings[l.ID] = l
	return l
}

func HaversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return R * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func (s *Store) ListListings(typ, status string, lat, lng *float64, radiusKm float64) []*Listing {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []*Listing{}
	for _, l := range s.listings {
		if typ != "" && l.Type != typ {
			continue
		}
		if status != "" && l.Status != status {
			continue
		}
		cp := *l
		s.fillBidStats(&cp)
		if lat != nil && lng != nil {
			d := HaversineKm(*lat, *lng, l.Lat, l.Lng)
			if radiusKm > 0 && d > radiusKm {
				continue
			}
			cp.DistanceKm = &d
		}
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DistanceKm != nil && out[j].DistanceKm != nil {
			return *out[i].DistanceKm < *out[j].DistanceKm
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *Store) fillBidStats(l *Listing) {
	count := 0
	var highest int64
	for _, b := range s.bids {
		if b.ListingID == l.ID && b.Status != "rejected" {
			count++
			if b.PricePerKg > highest {
				highest = b.PricePerKg
			}
		}
	}
	l.BidsCount = count
	l.HighestBidPerKg = highest
}

func (s *Store) GetListing(id string) *Listing {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.listings[id]
	if l == nil {
		return nil
	}
	cp := *l
	s.fillBidStats(&cp)
	return &cp
}

var ErrSubInactive = errors.New("subscription inactive")
var ErrNotOpen = errors.New("listing is not open")

func (s *Store) CreateBid(buyer *User, listingID string, pricePerKg int64) (*Bid, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.SubscriptionActive(buyer) {
		return nil, ErrSubInactive
	}
	l := s.listings[listingID]
	if l == nil {
		return nil, errors.New("listing not found")
	}
	if l.Status != "open" {
		return nil, ErrNotOpen
	}
	b := &Bid{
		ID: s.nextID("bid"), ListingID: listingID, BuyerID: buyer.ID, BuyerName: buyer.Name,
		PricePerKg: pricePerKg, TotalToman: int64(float64(pricePerKg) * l.WeightKg),
		Status: "pending", CreatedAt: time.Now().UTC(),
	}
	s.bids[b.ID] = b
	return b, nil
}

func (s *Store) BidsForListing(listingID string) []*Bid {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []*Bid{}
	for _, b := range s.bids {
		if b.ListingID == listingID {
			cp := *b
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PricePerKg > out[j].PricePerKg })
	return out
}

func (s *Store) BidsForBuyer(buyerID string) []*Bid {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []*Bid{}
	for _, b := range s.bids {
		if b.BuyerID == buyerID {
			cp := *b
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) AcceptBid(sellerID, listingID, bidID string) (*Listing, *Bid, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.listings[listingID]
	if l == nil {
		return nil, nil, errors.New("listing not found")
	}
	if l.SellerID != sellerID {
		return nil, nil, errors.New("not the listing owner")
	}
	if l.Status != "open" {
		return nil, nil, ErrNotOpen
	}
	b := s.bids[bidID]
	if b == nil || b.ListingID != listingID {
		return nil, nil, errors.New("bid not found")
	}
	for _, other := range s.bids {
		if other.ListingID == listingID {
			if other.ID == bidID {
				other.Status = "accepted"
			} else {
				other.Status = "rejected"
			}
		}
	}
	l.Status = "assigned"
	l.AssignedBidID = bidID
	l.AssignedBuyer = b.BuyerID
	cp := *l
	bc := *b
	return &cp, &bc, nil
}

func (s *Store) SetStatus(userID, listingID, status string) (*Listing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.listings[listingID]
	if l == nil {
		return nil, errors.New("listing not found")
	}
	isOwner := l.SellerID == userID
	isWinner := l.AssignedBuyer == userID
	if status == "completed" {
		if l.Status != "assigned" {
			return nil, errors.New("listing is not assigned")
		}
		if !isOwner && !isWinner {
			return nil, errors.New("not a party to this deal")
		}
	} else if status == "cancelled" {
		if !isOwner {
			return nil, errors.New("only the seller can cancel")
		}
		if l.Status != "open" && l.Status != "assigned" {
			return nil, errors.New("listing cannot be cancelled now")
		}
	} else {
		return nil, errors.New("bad status")
	}
	l.Status = status
	cp := *l
	return &cp, nil
}

// Seed inserts Persian demo data.
func (s *Store) Seed() {
	sara, _ := s.CreateUser("سارا محمدی", "sara@example.com", "Password1!", "seller", "09121234567", "")
	mina, _ := s.CreateUser("مینا رضایی", "mina@example.com", "Password1!", "seller", "09129876543", "")
	buyer, _ := s.CreateUser("علی راننده", "buyer@example.com", "Password1!", "buyer", "09121112233", "وانت نیسان - ۲۲ ب ۴۵۶ ایران ۱۱")
	old, _ := s.CreateUser("رضا خریدار", "oldbuyer@example.com", "Password1!", "buyer", "09123334455", "خاور - ۳۳ ج ۷۸۹ ایران ۲۲")
	now := time.Now().UTC()
	active := now.AddDate(0, 0, 20)
	expired := now.AddDate(0, 0, -5)
	s.mu.Lock()
	if u := s.users[buyer.ID]; u != nil {
		u.SubExpiresAt = &active
	}
	if u := s.users[old.ID]; u != nil {
		u.SubExpiresAt = &expired
	}
	s.mu.Unlock()

	s.CreateListing(sara, "cardboard", "کارتن انباری - حدود ۱۲۰ کیلو", 120, "کارتن‌های سالم و خشک، طبقه همکف، بارگیری آسان", 35.7219, 51.4036, "تهران، خیابان ولیعصر، کوچه بهار")
	s.CreateListing(sara, "iron", "آهن‌آلات ساختمانی", 850, "میلگرد و نبشی باقی‌مانده از ساخت‌وساز", 35.6892, 51.3890, "تهران، میدان انقلاب")
	s.CreateListing(mina, "plastic", "پلاستیک و بطری PET", 200, "بطری‌های فشرده‌شده در گونی", 35.7570, 51.4100, "تهران، سیدخندان")
	s.CreateListing(mina, "copper", "سیم و کابل مسی", 45, "ضایعات سیم مسی بدون روکش", 35.7000, 51.4500, "تهران، تهرانپارس")
	s.CreateListing(sara, "paper", "کاغذ باطله و کتاب", 300, "کتاب و جزوه قدیمی، بسته‌بندی‌شده", 35.6800, 51.4200, "تهران، میدان ونک")
	s.CreateListing(mina, "battery", "باتری فرسوده خودرو", 90, "۱۲ عدد باتری فرسوده خودرو", 35.6500, 51.3700, "تهران، صادقیه")
	_ = mina
}
