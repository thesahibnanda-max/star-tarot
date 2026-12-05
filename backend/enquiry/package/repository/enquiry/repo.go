package enquiry

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

const unreadablePrefix = "unreadable record: "

var ids = struct {
	sync.Mutex
	entropy *ulid.MonotonicEntropy
}{entropy: ulid.Monotonic(rand.Reader, 0)}

type Enquiry struct {
	ID             string    `json:"id" yaml:"id" bson:"_id"`
	ReceivedAt     time.Time `json:"received_at" yaml:"received_at" bson:"received_at"`
	PackageID      string    `json:"package_id" yaml:"package_id" bson:"package_id"`
	PackageLabel   string    `json:"package_label" yaml:"package_label" bson:"package_label"`
	Price          int       `json:"price" yaml:"price" bson:"price"`
	FirstTimeOffer bool      `json:"first_time_offer" yaml:"first_time_offer" bson:"first_time_offer"`
	ReadingType    string    `json:"reading_type" yaml:"reading_type" bson:"reading_type"`
	Language       string    `json:"language" yaml:"language" bson:"language"`
	Questions      []string  `json:"questions" yaml:"questions" bson:"questions"`
	Name           string    `json:"name" yaml:"name" bson:"name"`
	Age            *int      `json:"age" yaml:"age" bson:"age"`
	Email          string    `json:"email" yaml:"email" bson:"email"`
	Phone          string    `json:"phone" yaml:"phone" bson:"phone"`
	Details        string    `json:"details" yaml:"details" bson:"details"`
	ClientIP       string    `json:"client_ip" yaml:"client_ip" bson:"client_ip"`
}

type Record struct {
	Ref     string  `json:"ref" yaml:"ref"`
	Store   string  `json:"store" yaml:"store"`
	Enquiry Enquiry `json:"enquiry" yaml:"enquiry"`
}

type Repository interface {
	Name() string
	Save(ctx context.Context, enquiry Enquiry) error
	Oldest(ctx context.Context, limit int) ([]Record, error)
	Delete(ctx context.Context, refs []string) error
	Ping(ctx context.Context) error
	Close(ctx context.Context) error
}

type Saver interface {
	Save(ctx context.Context, enquiry Enquiry) (string, error)
}

func NewID() string {
	ids.Lock()
	defer ids.Unlock()
	return ulid.MustNew(ulid.Timestamp(time.Now()), ids.entropy).String()
}

func unreadable(ref, raw string) Enquiry {
	return Enquiry{ID: ref, Details: unreadablePrefix + raw}
}
