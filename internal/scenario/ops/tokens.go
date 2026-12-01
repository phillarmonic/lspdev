package ops

import (
	"sync"

	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// streamOptions reads from the metaModel which progress tokens a
// request's params accept: a partial result token when the method's
// partial results are lists, which concatenate, and a work-done token
// when its params mix in WorkDoneProgressParams.
func streamOptions(spec, method string) client.StreamOptions {
	m, err := models(spec)
	if err != nil {
		return client.StreamOptions{}
	}
	return m[method]
}

var models = func() func(string) (map[string]client.StreamOptions, error) {
	var mu sync.Mutex
	cache := map[string]map[string]client.StreamOptions{}
	return func(spec string) (map[string]client.StreamOptions, error) {
		mu.Lock()
		defer mu.Unlock()
		if m, ok := cache[spec]; ok {
			return m, nil
		}
		model, err := metamodel.Load(spec)
		if err != nil {
			return nil, err
		}
		structs := map[string]*metamodel.Structure{}
		for i := range model.Structures {
			structs[model.Structures[i].Name] = &model.Structures[i]
		}
		out := map[string]client.StreamOptions{}
		for _, r := range model.Requests {
			if r.Params == nil || r.Params.Kind != metamodel.KindReference {
				continue
			}
			s := structs[r.Params.Name]
			out[r.Method] = client.StreamOptions{
				Partial:  r.PartialResult != nil && isList(r.PartialResult) && has(structs, s, "partialResultToken"),
				WorkDone: has(structs, s, "workDoneToken"),
			}
		}
		cache[spec] = out
		return out, nil
	}
}()

// isList reports whether a partial result type is a list, or a choice
// between lists.
func isList(t *metamodel.Type) bool {
	switch t.Kind {
	case metamodel.KindArray:
		return true
	case metamodel.KindOr:
		for i := range t.Items {
			if !isList(&t.Items[i]) && !t.Items[i].IsNull() {
				return false
			}
		}
		return len(t.Items) > 0
	}
	return false
}

// has reports whether a structure, or anything it extends or mixes in,
// declares the property.
func has(structs map[string]*metamodel.Structure, s *metamodel.Structure, prop string) bool {
	if s == nil {
		return false
	}
	for _, p := range s.Properties {
		if p.Name == prop {
			return true
		}
	}
	for _, list := range [][]metamodel.Type{s.Extends, s.Mixins} {
		for _, t := range list {
			if t.Kind == metamodel.KindReference && has(structs, structs[t.Name], prop) {
				return true
			}
		}
	}
	return false
}
