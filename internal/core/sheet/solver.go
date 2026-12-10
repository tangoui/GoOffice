package sheet

import (
	"context"
	"errors"
	"math"
	"slices"

	"gonum.org/v1/gonum/mat"
	"gonum.org/v1/gonum/optimize/convex/lp"

	"onepage-office/internal/core/i18n"
)

type SolverRelation string

const (
	SolverLE SolverRelation = "<="
	SolverGE SolverRelation = ">="
	SolverEQ SolverRelation = "="
)

type SolverConstraint struct {
	Cell     Ref
	Relation SolverRelation
	Limit    float64
	LimitRef *Ref
}

type SolverOptions struct {
	Sheet                         string
	Objective                     Ref
	Variables                     []Ref
	Constraints                   []SolverConstraint
	Maximize, Nonnegative, Linear bool
}

type solverModel struct {
	*scenario
	SolverOptions
}

func (w *Workbook) Solve(ctx context.Context, options SolverOptions) ([]float64, error) {
	ws, err := w.requireSheet(options.Sheet)
	if err != nil {
		return nil, err
	}
	if !validScenarioRef(ws, options.Objective) || ws.Cell(options.Objective.Row, options.Objective.Col).Formula == "" ||
		len(options.Variables) == 0 || len(options.Variables) > 64 || len(options.Constraints) > 128 {
		return nil, i18n.Error("sheet.m6.whatIfInput")
	}
	x := make([]float64, len(options.Variables))
	used := make(map[Ref]bool)
	for i, ref := range options.Variables {
		if !scenarioInput(ws, ref) || used[depKey(ref, "")] {
			return nil, i18n.Error("sheet.m6.whatIfInput")
		}
		used[depKey(ref, "")] = true
		x[i] = ws.Cell(ref.Row, ref.Col).Value.Num
		if options.Nonnegative {
			x[i] = max(0, x[i])
		}
	}
	for _, constraint := range options.Constraints {
		if !validScenarioRef(ws, constraint.Cell) || constraint.LimitRef != nil && !validScenarioRef(ws, *constraint.LimitRef) ||
			!finite(constraint.Limit) || constraint.Relation != SolverLE && constraint.Relation != SolverGE && constraint.Relation != SolverEQ {
			return nil, i18n.Error("sheet.m6.whatIfInput")
		}
	}
	eval, err := w.scenario(ctx, ws)
	if err != nil {
		return nil, err
	}
	defer eval.file.Close()
	model := solverModel{scenario: eval, SolverOptions: options}
	if options.Linear {
		return model.linear(x)
	}
	return model.nonlinear(x)
}

func (m solverModel) evaluate(x []float64) ([]float64, error) {
	for i, value := range x {
		if err := m.set(m.Variables[i], value); err != nil {
			return nil, err
		}
	}
	values := make([]float64, len(m.Constraints)+1)
	var err error
	values[0], err = m.number(m.Objective)
	if err != nil {
		return nil, err
	}
	if m.Maximize {
		values[0] = -values[0]
	}
	for i, constraint := range m.Constraints {
		v, err := m.number(constraint.Cell)
		if err != nil {
			return nil, err
		}
		limit := constraint.Limit
		if constraint.LimitRef != nil {
			limit, err = m.number(*constraint.LimitRef)
			if err != nil {
				return nil, err
			}
		}
		values[i+1] = v - limit
	}
	return values, nil
}

func (m solverModel) gradients(x, base []float64, linear bool) ([][]float64, error) {
	gradient := make([][]float64, len(base))
	for i := range gradient {
		gradient[i] = make([]float64, len(x))
	}
	sample := slices.Clone(x)
	for j, value := range x {
		delta := 1e-5 * max(1, math.Abs(value))
		if linear {
			delta = 1
		}
		sample[j] = value + delta
		next, err := m.evaluate(sample)
		if err != nil {
			return nil, err
		}
		if linear {
			sample[j] = value + 2*delta
		} else {
			sample[j] = value - delta
		}
		other, err := m.evaluate(sample)
		if err != nil {
			return nil, err
		}
		sample[j] = value
		for i := range base {
			if linear {
				gradient[i][j] = (next[i] - base[i]) / delta
				if math.Abs(other[i]-2*next[i]+base[i]) > 1e-7*max(1, math.Abs(other[i])) {
					return nil, i18n.Error("sheet.m6.solverNotLinear")
				}
			} else {
				gradient[i][j] = (next[i] - other[i]) / (2 * delta)
			}
		}
	}
	return gradient, nil
}

func (m solverModel) step(x, values []float64, gradient [][]float64, radius float64) ([]float64, error) {
	count := len(x)
	var matrix, bounds []float64
	add := func(row []float64, sign, bound float64) {
		for _, value := range row {
			matrix = append(matrix, value*sign)
		}
		bounds = append(bounds, bound)
	}
	for i, constraint := range m.Constraints {
		row, value := gradient[i+1], values[i+1]
		if constraint.Relation == SolverLE || constraint.Relation == SolverEQ {
			add(row, 1, -value)
		}
		if constraint.Relation == SolverGE || constraint.Relation == SolverEQ {
			add(row, -1, value)
		}
	}
	for i := range x {
		if math.IsInf(radius, 1) && !m.Nonnegative {
			break
		}
		row := make([]float64, count)
		row[i] = 1
		if !math.IsInf(radius, 1) {
			add(row, 1, radius)
		}
		lower := radius
		if m.Nonnegative {
			lower = min(lower, x[i])
		}
		add(row, -1, lower)
	}
	if len(bounds) == 0 {
		if slices.ContainsFunc(gradient[0], func(x float64) bool { return x != 0 }) {
			return nil, lp.ErrUnbounded
		}
		return make([]float64, count), nil
	}
	// Variables with no coefficients must be fixed or the objective is
	// unbounded. Fix flat directions to their current values.
	for i, objective := range gradient[0] {
		used := false
		for row := range bounds {
			used = used || matrix[row*count+i] != 0
		}
		if !used {
			if objective != 0 {
				return nil, lp.ErrUnbounded
			}
			row := make([]float64, count)
			row[i] = 1
			add(row, 1, 0)
			add(row, -1, 0)
		}
	}
	objective, standard, rhs := lp.Convert(gradient[0], mat.NewDense(len(bounds), count, matrix), bounds, nil, nil)
	_, solution, err := lp.Simplex(objective, standard, rhs, 1e-9, nil)
	if err != nil {
		return nil, err
	}
	delta := make([]float64, count)
	for i := range delta {
		delta[i] = solution[i] - solution[count+i]
	}
	return delta, nil
}

func (m solverModel) linear(x []float64) ([]float64, error) {
	values, err := m.evaluate(x)
	if err != nil {
		return nil, err
	}
	gradient, err := m.gradients(x, values, true)
	if err != nil {
		return nil, err
	}
	// A second, mixed sample detects cross terms invisible to individual
	// finite differences at the starting point.
	sample := slices.Clone(x)
	for i := range sample {
		sample[i] += float64(i+1) * .61
	}
	check, err := m.evaluate(sample)
	if err != nil {
		return nil, err
	}
	for i, v := range values {
		for j, d := range gradient[i] {
			v += d * (sample[j] - x[j])
		}
		if math.Abs(v-check[i]) > 1e-7*max(1, math.Abs(check[i])) {
			return nil, i18n.Error("sheet.m6.solverNotLinear")
		}
	}
	delta, err := m.step(x, values, gradient, math.Inf(1))
	switch {
	case errors.Is(err, lp.ErrUnbounded):
		return nil, i18n.Error("sheet.m6.solverUnbounded")
	case err != nil:
		return nil, i18n.Error("sheet.m6.noSolution")
	}
	for i := range x {
		x[i] += delta[i]
	}
	check, err = m.evaluate(x)
	if err != nil || m.violation(check) > 1e-6 {
		return nil, i18n.Error("sheet.m6.noSolution")
	}
	return x, nil
}

func (m solverModel) violation(values []float64) float64 {
	violation := 0.0
	for i, constraint := range m.Constraints {
		v := values[i+1]
		switch constraint.Relation {
		case SolverLE:
			violation += max(0, v)
		case SolverGE:
			violation += max(0, -v)
		case SolverEQ:
			violation += math.Abs(v)
		}
	}
	return violation
}

// nonlinear uses a finite-difference reduced-gradient approximation. The
// linearized constraints determine feasible directions at each iterate.
func (m solverModel) nonlinear(x []float64) ([]float64, error) {
	values, err := m.evaluate(x)
	if err != nil {
		return nil, err
	}
	radius := 1.0
	for _, v := range x {
		radius = max(radius, math.Abs(v))
	}
	for range 120 {
		gradient, err := m.gradients(x, values, false)
		if err != nil {
			return nil, err
		}
		delta, err := m.step(x, values, gradient, radius)
		if err != nil {
			if m.violation(values) > 1e-6 && radius < 1e6 {
				radius *= 2
				continue
			}
			return nil, i18n.Error("sheet.m6.noSolution")
		}
		next := slices.Clone(x)
		for i := range next {
			next[i] += delta[i]
		}
		after, err := m.evaluate(next)
		penalty := 100 * max(1, math.Abs(values[0]))
		if err == nil && after[0]+penalty*m.violation(after) < values[0]+penalty*m.violation(values)-1e-12 {
			x, values = next, after
		} else {
			radius *= .5
		}
		if radius < 1e-6 {
			if m.violation(values) < 1e-5 {
				return x, nil
			}
			break
		}
	}
	return nil, i18n.Error("sheet.m6.noSolution")
}
