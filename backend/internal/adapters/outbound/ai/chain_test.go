package ai

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// stubEnricher es un eslabón falso que cuenta sus llamadas.
type stubEnricher struct {
	enabled bool
	name    string
	err     error
	calls   int
	onCall  func()
}

func (s *stubEnricher) Enabled() bool { return s.enabled }

func (s *stubEnricher) LookupByText(_ context.Context, _ dto.AILookupCmd) (dto.ProductSuggestion, error) {
	s.calls++
	if s.onCall != nil {
		s.onCall()
	}
	if s.err != nil {
		return dto.ProductSuggestion{}, s.err
	}
	return dto.ProductSuggestion{Name: s.name}, nil
}

func (s *stubEnricher) LookupByPicture(ctx context.Context, cmd dto.PictureLookupCmd) (dto.PictureSuggestion, error) {
	p, err := s.LookupByText(ctx, dto.AILookupCmd{})
	return dto.PictureSuggestion{ProductSuggestion: p}, err
}

func TestChainUsesLocalFirst(t *testing.T) {
	// Arrange
	local := &stubEnricher{enabled: true, name: "local"}
	cloud := &stubEnricher{enabled: true, name: "cloud"}
	c := NewChainEnricher(local, cloud)

	// Act
	got, err := c.LookupByPicture(context.Background(), dto.PictureLookupCmd{})

	// Assert
	if err != nil || got.Name != "local" || cloud.calls != 0 {
		t.Fatalf("got %q, err %v, cloud calls %d", got.Name, err, cloud.calls)
	}
}

func TestChainFallsBackWhenLocalFails(t *testing.T) {
	for _, localErr := range []error{
		fmt.Errorf("%w: local model unreachable", out.ErrUpstream),
		out.ErrNoMatch,
	} {
		// Arrange
		local := &stubEnricher{enabled: true, err: localErr}
		cloud := &stubEnricher{enabled: true, name: "cloud"}
		c := NewChainEnricher(local, cloud)

		// Act
		got, err := c.LookupByText(context.Background(), dto.AILookupCmd{})

		// Assert
		if err != nil || got.Name != "cloud" || local.calls != 1 {
			t.Fatalf("local %v: got %q, err %v", localErr, got.Name, err)
		}
	}
}

func TestChainSkipsDisabledAndNil(t *testing.T) {
	// Arrange
	disabled := &stubEnricher{enabled: false, name: "disabled"}
	cloud := &stubEnricher{enabled: true, name: "cloud"}
	c := NewChainEnricher(nil, disabled, cloud)

	// Act
	got, err := c.LookupByText(context.Background(), dto.AILookupCmd{})

	// Assert
	if err != nil || got.Name != "cloud" || disabled.calls != 0 || !c.Enabled() {
		t.Fatalf("got %q, err %v, disabled calls %d", got.Name, err, disabled.calls)
	}
}

func TestChainEnabled(t *testing.T) {
	// Arrange / Act / Assert
	if NewChainEnricher().Enabled() || NewChainEnricher(&stubEnricher{}).Enabled() {
		t.Fatal("a chain without enabled links must be disabled")
	}
	if !NewChainEnricher(&stubEnricher{}, &stubEnricher{enabled: true}).Enabled() {
		t.Fatal("one enabled link enables the chain")
	}
}

func TestChainPrefersNoMatchOverUpstream(t *testing.T) {
	// Arrange: el local no reconoce la foto y la nube está caída.
	local := &stubEnricher{enabled: true, err: out.ErrNoMatch}
	cloud := &stubEnricher{enabled: true, err: fmt.Errorf("%w: status 401", out.ErrUpstream)}
	c := NewChainEnricher(local, cloud)

	// Act
	_, err := c.LookupByPicture(context.Background(), dto.PictureLookupCmd{})

	// Assert
	if !errors.Is(err, out.ErrNoMatch) {
		t.Fatalf("err = %v, want ErrNoMatch", err)
	}
}

func TestChainReturnsLastUpstreamError(t *testing.T) {
	// Arrange
	local := &stubEnricher{enabled: true, err: fmt.Errorf("%w: local", out.ErrUpstream)}
	cloud := &stubEnricher{enabled: true, err: fmt.Errorf("%w: cloud", out.ErrUpstream)}
	c := NewChainEnricher(local, cloud)

	// Act
	_, err := c.LookupByText(context.Background(), dto.AILookupCmd{})

	// Assert
	if !errors.Is(err, out.ErrUpstream) || err.Error() != "upstream service failed: cloud" {
		t.Fatalf("err = %v", err)
	}
}

func TestChainStopsWhenCanceled(t *testing.T) {
	// Arrange: la petición se cancela mientras responde el modelo local.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	local := &stubEnricher{enabled: true, err: context.Canceled, onCall: cancel}
	cloud := &stubEnricher{enabled: true, name: "cloud"}
	c := NewChainEnricher(local, cloud)

	// Act
	_, err := c.LookupByText(ctx, dto.AILookupCmd{})

	// Assert
	if !errors.Is(err, context.Canceled) || cloud.calls != 0 {
		t.Fatalf("err = %v, cloud calls %d", err, cloud.calls)
	}
}
