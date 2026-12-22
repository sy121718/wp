package masterdataservice

import (
	"errors"
	"testing"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
)

func TestBuildChangeRowsBatchRejectsMixedProjects(t *testing.T) {
	id1 := "11111111-1111-1111-1111-111111111111"
	id2 := "22222222-2222-2222-2222-222222222222"
	mixed := []*masterdatacontract.ChangeInput{
		{
			ProjectID:  "proj-a",
			EntityType: masterdataenums.EntityProduct,
			EntityID:   id1,
			Action:     masterdataenums.ActionUpdate,
			Origin:     masterdataenums.OriginProduct,
			Before:     masterdatacontract.FieldSnapshot{"name": "a"},
			After:      masterdatacontract.FieldSnapshot{"name": "b"},
		},
		{
			ProjectID:  "proj-b",
			EntityType: masterdataenums.EntityProduct,
			EntityID:   id2,
			Action:     masterdataenums.ActionUpdate,
			Origin:     masterdataenums.OriginProduct,
			Before:     masterdatacontract.FieldSnapshot{"name": "c"},
			After:      masterdatacontract.FieldSnapshot{"name": "d"},
		},
	}
	if _, err := buildChangeRowsBatch(mixed); !errors.Is(err, masterdataenums.Err(masterdataenums.ErrProjectRequired)) {
		t.Fatalf("混工程批次应返回 ErrProjectRequired，实际：%v", err)
	}

	same := []*masterdatacontract.ChangeInput{mixed[0], {
		ProjectID:  "proj-a",
		EntityType: masterdataenums.EntityProduct,
		EntityID:   id2,
		Action:     masterdataenums.ActionUpdate,
		Origin:     masterdataenums.OriginProduct,
		Before:     masterdatacontract.FieldSnapshot{"name": "c"},
		After:      masterdatacontract.FieldSnapshot{"name": "d"},
	}}
	rows, err := buildChangeRowsBatch(same)
	if err != nil {
		t.Fatalf("同工程合法批次应通过，实际：%v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("期望 2 行审计记录，实际 %d", len(rows))
	}
}
