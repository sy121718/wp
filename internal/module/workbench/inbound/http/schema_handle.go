package workbenchhttp

import (
	"sync"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder"
)

var componentSchemaSnapshot = sync.OnceValues(func() (map[string]json.RawMessage, error) {
	return builder.ComponentSchemas()
})

var componentSchemaSnapshotFunc = componentSchemaSnapshot

func componentsForCanvas() (map[string]json.RawMessage, error) {
	return componentSchemaSnapshotFunc()
}
