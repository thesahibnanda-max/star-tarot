package enquiry

import (
	"context"
	"sync"
)

type fakeRepo struct {
	mu    sync.Mutex
	name  string
	err   error
	saved []Enquiry
}

func (f *fakeRepo) Name() string { return f.name }

func (f *fakeRepo) Save(ctx context.Context, e Enquiry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	f.saved = append(f.saved, e)
	return nil
}

func (f *fakeRepo) Oldest(context.Context, int) ([]Record, error) { return nil, nil }
func (f *fakeRepo) Delete(context.Context, []string) error        { return nil }
func (f *fakeRepo) Ping(context.Context) error                    { return nil }
func (f *fakeRepo) Close(context.Context) error                   { return nil }

func (f *fakeRepo) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.saved)
}
