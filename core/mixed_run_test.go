package core

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dagger/dagger/dagql"
	"github.com/dagger/dagger/engine/engineutil"
)

// overMixedRuntime runs functions whose code, while over is set, made a call
// that computed over a mixed run.
type overMixedRuntime struct {
	*moduleOwnershipRuntime
	over bool
}

func (r *overMixedRuntime) AsRuntime() (Runtime, bool) { return r, true }

func (r *overMixedRuntime) CloneForModuleSource(*ModuleSource) SDK { return r }

func (r *overMixedRuntime) Runtime(context.Context, *SchemaBuilder, dagql.ObjectResult[*ModuleSource]) (ModuleRuntime, error) {
	return r, nil
}

func (r *overMixedRuntime) Call(ctx context.Context, md *engineutil.ExecutionMetadata, call *FunctionCall, mod dagql.ObjectResult[*Module]) error {
	if r.over {
		// The request of the function's code, which carries the function call
		// and nothing of the resolver that runs it.
		code := ContextWithQuery(context.Background(), NewRoot(&mockServer{functionCall: call}))
		if err := NoteCallOverMixedRun(code); err != nil {
			return err
		}
	}
	return r.moduleOwnershipRuntime.Call(ctx, md, call, mod)
}

// A function whose code made a call over a mixed run is run again for another
// session, which would otherwise be given what it returned.
func TestFunctionOverAMixedRunIsItsSessions(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		over bool
		runs int
	}{
		"its calls computed over one run":  {over: false, runs: 1},
		"a call computed over a mixed run": {over: true, runs: 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newModuleOwnershipTest(t)
			runtime := &overMixedRuntime{moduleOwnershipRuntime: f.runtime, over: tc.over}
			for _, session := range []string{"first", "second"} {
				ctx := f.session(session)
				mod := f.module(ctx, "example", moduleOwnershipModuleOpts{explicitConstructor: true})
				mod.Self().Source.Value.Self().SDKImpl = runtime
				f.install(ctx, f.dag, mod)
				var obj dagql.ObjectResult[*ModuleObject]
				require.NoError(t, f.dag.Select(ctx, f.dag.Root(), &obj, dagql.Selector{Field: "example"}))
			}
			require.Equal(t, tc.runs, f.runtime.constructed())
		})
	}
}

// A call over a mixed run that no function made has no function call to tell,
// which is no error.
func TestACallOverAMixedRunThatNoFunctionMade(t *testing.T) {
	t.Parallel()

	// a plain client's call, and a call that is no client's
	require.NoError(t, NoteCallOverMixedRun(ContextWithQuery(t.Context(), NewRoot(&mockServer{}))))
	require.NoError(t, NoteCallOverMixedRun(t.Context()))
}
