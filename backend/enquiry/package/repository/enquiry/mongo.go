package enquiry

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
	"go.mongodb.org/mongo-driver/mongo/writeconcern"
)

const MongoStore = "mongo"

type MongoConfig struct {
	URI        string `json:"uri" yaml:"uri" validate:"required"`
	Database   string `json:"database" yaml:"database" validate:"required,max=63"`
	Collection string `json:"collection" yaml:"collection" validate:"required,max=120"`
}

type mongoRepo struct {
	client     *mongo.Client
	collection *mongo.Collection
}

func mongoClientOptions(uri string) *options.ClientOptions {
	return options.Client().
		ApplyURI(uri).
		SetAppName("star-tarot").
		SetConnectTimeout(10 * time.Second).
		SetServerSelectionTimeout(5 * time.Second).
		SetRetryWrites(true).
		SetRetryReads(true).
		SetWriteConcern(writeconcern.Majority())
}

func NewMongo(config MongoConfig) (Repository, error) {
	opts := mongoClientOptions(config.URI)
	if err := opts.Validate(); err != nil {
		return nil, errors.New("enquiry: mongo uri is invalid")
	}
	client, err := mongo.Connect(context.Background(), opts)
	if err != nil {
		return nil, fmt.Errorf("enquiry: mongo client: %w", err)
	}
	return &mongoRepo{client: client, collection: client.Database(config.Database).Collection(config.Collection)}, nil
}

func (r *mongoRepo) Name() string {
	return MongoStore
}

func (r *mongoRepo) Save(ctx context.Context, enquiry Enquiry) error {
	_, err := r.collection.InsertOne(ctx, enquiry)
	if err == nil || mongo.IsDuplicateKeyError(err) {
		return nil
	}
	return fmt.Errorf("mongo insert: %w", err)
}

func (r *mongoRepo) Oldest(ctx context.Context, limit int) ([]Record, error) {
	cursor, err := r.collection.Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, fmt.Errorf("mongo find: %w", err)
	}
	defer func() { _ = cursor.Close(context.WithoutCancel(ctx)) }()

	records := make([]Record, 0, limit)
	for cursor.Next(ctx) {
		raw := bson.Raw(append([]byte(nil), cursor.Current...))
		id, ok := raw.Lookup("_id").StringValueOK()
		if !ok {
			continue
		}
		var enquiry Enquiry
		if err := bson.Unmarshal(raw, &enquiry); err != nil {
			enquiry = unreadable(id, raw.String())
		}
		records = append(records, Record{Ref: id, Store: MongoStore, Enquiry: enquiry})
	}
	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("mongo read: %w", err)
	}
	return records, nil
}

func (r *mongoRepo) Delete(ctx context.Context, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	if _, err := r.collection.DeleteMany(ctx, bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: refs}}}}); err != nil {
		return fmt.Errorf("mongo delete: %w", err)
	}
	return nil
}

func (r *mongoRepo) Ping(ctx context.Context) error {
	return r.client.Ping(ctx, readpref.Primary())
}

func (r *mongoRepo) Close(ctx context.Context) error {
	return r.client.Disconnect(ctx)
}
