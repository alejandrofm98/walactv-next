package api

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMetadataServiceShutdownCancelsAndWaitsForTrackedWork(t *testing.T) {
	m := &metadataService{}
	started := make(chan struct{})
	finished := make(chan struct{})
	if !m.startWork(time.Minute, func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(finished)
	}) {
		t.Fatal("startWork rejected work before shutdown")
	}
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := m.shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	select {
	case <-finished:
	default:
		t.Fatal("shutdown returned before tracked work finished")
	}
	if m.startWork(time.Second, func(context.Context) {}) {
		t.Fatal("startWork accepted work after shutdown")
	}
}

func TestMetadataServiceCanonicalFlightAfterShutdownIsCanceled(t *testing.T) {
	m := newMetadataService(Config{})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := m.shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	result := m.canonicalFlight(context.Background(), "details/movie/1/es-ES", func(context.Context) metadataPublicData {
		t.Fatal("loader must not run after shutdown")
		return metadataPublicData{}
	})
	if !errors.Is(result.err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", result.err)
	}
}
