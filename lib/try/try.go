package try

import "github.com/getevo/evo/v2/lib/panics"

const rethrow_panic = "_____rethrow"

type (
	Error     any
	exception struct {
		finally   func()
		Error     Error
		Recovered *panics.Recovered
	}
)

func Throw() {
	panic(rethrow_panic)
}

func This(f func()) (e exception) {
	e = exception{nil, nil, nil}
	// catch error in
	var pc panics.Catcher
	pc.Try(f)
	recovered := pc.Recovered()
	e.Error = recovered.AsError()
	e.Recovered = pc.Recovered()
	return
}

func (e exception) Catch(f func(err *panics.Recovered)) {
	// Finally always runs, after the catch handler (even if the handler panics).
	if e.finally != nil {
		defer e.finally()
	}
	if e.Error != nil {
		f(e.Recovered)
	}
}

func (e exception) Finally(f func()) (e2 exception) {
	if e.finally != nil {
		panic("finally was only set")
	}
	e2 = e
	e2.finally = f
	return
}
