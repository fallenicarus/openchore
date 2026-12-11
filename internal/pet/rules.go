package pet

import (
	"context"
	"log"

	"github.com/liftedkilt/openchore/internal/model"
)

// RulesSource reads the farm's stored ruleset (store.Store does).
type RulesSource interface {
	GetPetRules(ctx context.Context) (model.PetRules, error)
}

// Rules is the one place code asks which ruleset is in force: branch on
// Rules(ctx, s).IsNew(). If the settings can't be read it falls back to
// Classic with the New defaults, so a read error never changes behaviour.
func Rules(ctx context.Context, src RulesSource) model.PetRules {
	r, err := src.GetPetRules(ctx)
	if err != nil {
		log.Printf("pets: reading ruleset: %v (using classic)", err)
		return model.PetRules{Ruleset: model.PetRulesetClassic, NewRules: model.DefaultPetNewRules()}
	}
	return r
}
