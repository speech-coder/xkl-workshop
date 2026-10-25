package tiers

import (
	"encoding/json/v2"
	"strings"
	"testing"
)

// An edit is JSON on the wire (the page sends it, and the tests write it): what is set is written, what is not is
// left out. Under encoding/json/v2 `omitempty` would leave out a pointer to an empty string, which is a label
// cleared, so these fields are `omitzero`.
func TestAnEditThatClearsALabelKeepsItsEmptyText(t *testing.T) {
	b, err := json.Marshal(Edit{Item: 1, Index: 2, Text: new("")})
	if err != nil || string(b) != `{"item":1,"index":2,"text":""}` {
		t.Errorf("%s %v", b, err)
	}
	var back Edit
	if err := json.Unmarshal(b, &back); err != nil || back.Text == nil || *back.Text != "" {
		t.Errorf("%+v %v", back, err)
	}
	// what is not set is not written, and a time of zero is a time
	b, _ = json.Marshal(Edit{Item: 1, Index: 1, T0: new(float64(0))})
	if string(b) != `{"item":1,"index":1,"t0_s":0}` {
		t.Errorf("%s", b)
	}
	b, _ = json.Marshal(Edit{Item: 1, Index: 1})
	if string(b) != `{"item":1,"index":1}` {
		t.Errorf("%s", b)
	}
	b, _ = json.Marshal(Edit{Item: 3, Delete: true})
	if !strings.Contains(string(b), `"delete":true`) || strings.Contains(string(b), "insert") {
		t.Errorf("%s", b)
	}
}

// What the page sends, in the case it sends it, is read; a name in another case is not a name (v1 matched them
// loosely, v2 does not).
func TestEditNamesAreMatchedExactly(t *testing.T) {
	var e Edit
	if err := json.Unmarshal([]byte(`{"item":1,"index":2,"t_s":1.5,"text":"V"}`), &e); err != nil || e.T == nil || *e.T != 1.5 || *e.Text != "V" {
		t.Errorf("%+v %v", e, err)
	}
	var loose Edit
	if err := json.Unmarshal([]byte(`{"Item":1,"INDEX":2,"T_S":1.5}`), &loose); err != nil || loose.Item != 0 || loose.Index != 0 || loose.T != nil {
		t.Errorf("a name in another case was taken: %+v %v", loose, err)
	}
}
