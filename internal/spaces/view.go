package spaces

import (
	"context"
	"encoding/json"
)

// View is the published client view, without TSX source or build history.
// Chat previews and full Space pages share this cached payload.
type View struct {
	Space Space  `json:"space"`
	HTML  string `json:"html"`
	Data  Data   `json:"data"`
	State State  `json:"state"`
}

func (s *Store) View(ctx context.Context, id string) (View, error) {
	metadata, err := s.Get(ctx, id)
	v := View{Space: metadata, Data: Data{Value: json.RawMessage(`{}`)}}
	if err != nil {
		return v, err
	}
	if metadata.Archived {
		return v, nil
	}
	v.Data, err = s.ReadData(ctx, id)
	if err != nil {
		return v, err
	}
	if metadata.Revision > 0 {
		r, e := s.Release(ctx, id, 0)
		if e != nil {
			return v, e
		}
		v.HTML = r.HTML
	}
	v.State, err = s.State(ctx, id)
	return v, err
}
