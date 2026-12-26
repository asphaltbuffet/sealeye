package sealeye

import (
	"errors"
	"math"
	"testing"
)

func TestRules(t *testing.T) {
	t.Parallel()

	odd := Check(func(n int) error {
		if n%2 == 0 {
			return errors.New("must be odd")
		}

		return nil
	})

	nan, nan32, inf := math.NaN(), float32(math.NaN()), math.Inf(1)

	tests := map[string]struct {
		got  error
		want string
	}{
		"min fails":           {Min(2015).check(2014), "must be at least 2015"},
		"min passes":          {Min(2015).check(2015), ""},
		"max fails":           {Max(25).check(26), "must be at most 25"},
		"max passes":          {Max(25).check(25), ""},
		"range below":         {Range(1, 25).check(0), "must be between 1 and 25"},
		"range above":         {Range(1, 25).check(26), "must be between 1 and 25"},
		"range low edge":      {Range(1, 25).check(1), ""},
		"range high edge":     {Range(1, 25).check(25), ""},
		"min rejects NaN":     {Min(0.5).check(nan), "must be at least 0.5"},
		"max rejects NaN":     {Max(2.0).check(nan), "must be at most 2"},
		"range rejects NaN":   {Range(0.5, 2.0).check(nan), "must be between 0.5 and 2"},
		"min rejects NaN32":   {Min[float32](0.5).check(nan32), "must be at least 0.5"},
		"max rejects NaN32":   {Max[float32](2).check(nan32), "must be at most 2"},
		"range rejects NaN32": {Range[float32](0.5, 2).check(nan32), "must be between 0.5 and 2"},
		"if set rejects NaN":  {IfSet(Min(0.5)).check(&nan), "must be at least 0.5"},
		"each rejects NaN":    {Each(Max(2.0)).check([]float64{1, nan}), "must be at most 2"},
		"min passes +Inf":     {Min(0.0).check(inf), ""},
		"max passes -Inf":     {Max(0.0).check(-inf), ""},
		"range fails on +Inf": {Range(0.5, 2.0).check(inf), "must be between 0.5 and 2"},
		"range fails on -Inf": {Range(0.5, 2.0).check(-inf), "must be between 0.5 and 2"},
		"one of fails":        {OneOf("go", "py").check("c"), "must be one of: go, py"},
		"one of passes":       {OneOf("go", "py").check("py"), ""},
		"not empty fails":     {NotEmpty().check(""), "must not be empty"},
		"not empty passes":    {NotEmpty().check("x"), ""},
		"custom rule fails":   {odd.check(2), "must be odd"},
		"custom rule passes":  {odd.check(3), ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := ""
			if tt.got != nil {
				got = tt.got.Error()
			}

			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
