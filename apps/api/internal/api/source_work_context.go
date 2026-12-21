package api

import (
	"context"
	"net/url"
)

type sourceWorkLease struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// sourceWorkContextLocked returns a context shared by every in-memory copy of
// this source. Rotating it cancels provider requests that still hold the old
// credentials, including jobs that loaded the source from PostgreSQL.
func (s *privateState) sourceWorkContextLocked(sourceID string) context.Context {
	if lease, ok := s.sourceWork[sourceID]; ok {
		return lease.ctx
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.sourceWork[sourceID] = sourceWorkLease{ctx: ctx, cancel: cancel}
	return ctx
}

func (s *privateState) rotateSourceWorkContextLocked(sourceID string) context.Context {
	if lease, ok := s.sourceWork[sourceID]; ok {
		lease.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.sourceWork[sourceID] = sourceWorkLease{ctx: ctx, cancel: cancel}
	return ctx
}

func (s *privateState) blockSourceWorkContextLocked(sourceID string) {
	if lease, ok := s.sourceWork[sourceID]; ok {
		lease.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.sourceWork[sourceID] = sourceWorkLease{ctx: ctx, cancel: cancel}
}

func bindSourceWorkContext(parent, sourceCtx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	if sourceCtx == nil {
		return ctx, cancel
	}
	stop := context.AfterFunc(sourceCtx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

func (s *privateState) sourceProviderCall(ctx context.Context, src *source, action string, extra url.Values) (map[string]any, error) {
	if src == nil {
		return nil, errSourceRemoved
	}
	requestCtx, cancel := bindSourceWorkContext(ctx, src.workContext)
	defer cancel()
	return s.providerCall(requestCtx, src.Base, src.Username, src.Password, action, extra)
}
