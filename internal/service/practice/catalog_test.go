package practice

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestQuizzesDisabled(t *testing.T) {
	tests := []struct {
		name string
		cat  *domain.Catalog
		want []study.ItemKind
	}{
		{
			name: "default catalog has no particle or cloze pack",
			cat:  domain.DefaultCatalog(),
			want: []study.ItemKind{domain.ItemParticle, domain.ItemCloze},
		},
		{
			name: "empty catalog keeps only kana",
			cat:  &domain.Catalog{},
			want: []study.ItemKind{domain.ItemVocab, domain.ItemVerb, domain.ItemAdjective, domain.ItemParticle, domain.ItemCloze, domain.ItemKanji},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BuildQuizzes(tt.cat).Disabled(); !slices.Equal(got, tt.want) {
				t.Errorf("Disabled() = %v, want %v", got, tt.want)
			}
		})
	}
}
