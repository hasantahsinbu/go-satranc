// Package rating implements a self-contained Glicko-2 rating calculator.
package rating

import (
	"math"
	"sync"
)

const (
	scale        = 173.7178
	q            = math.Ln10 / 400
	tau          = 0.5
	epsilon      = 0.000001
	initialR     = 1500.0
	initialRD    = 350.0
	initialSigma = 0.06
)

// Rating is a Glicko-2 rating in the familiar 1500/RD scale.
type Rating struct {
	Rating     float64
	Deviation  float64
	Volatility float64
}

// Outcome is one game result from the rated player's perspective.
type Outcome struct {
	Opponent Rating
	Score    float64 // 1 win, 0.5 draw, 0 loss
}

// New returns the standard provisional rating.
func New() Rating {
	return Rating{Rating: initialR, Deviation: initialRD, Volatility: initialSigma}
}

func g(phi float64) float64 {
	return 1 / math.Sqrt(1+3*phi*phi/(math.Pi*math.Pi))
}

func expected(mu, muJ, gJ float64) float64 {
	return 1 / (1 + math.Exp(-gJ*(mu-muJ)))
}

func volatilityObjective(x, delta, phi, v, a float64) float64 {
	ex := math.Exp(x)
	den := phi*phi + v + ex
	return ex*(delta*delta-phi*phi-v-ex)/(2*den*den) - (x-a)/(tau*tau)
}

func updateVolatility(sigma, delta, phi, v float64) float64 {
	a := math.Log(sigma * sigma)
	f := func(x float64) float64 { return volatilityObjective(x, delta, phi, v, a) }
	var B float64
	if delta*delta > phi*phi+v {
		B = math.Log(delta*delta - phi*phi - v)
	} else {
		B = a
		for k := 1; k <= 100; k++ {
			B = a - float64(k)*tau
			if f(B) < 0 {
				break
			}
		}
	}
	A := a
	fA, fB := f(A), f(B)
	for math.Abs(B-A) > epsilon {
		C := A + (A-B)*fA/(fB-fA)
		fC := f(C)
		if fC*fB <= 0 {
			A, fA = B, fB
		} else {
			fA = fA / 2
		}
		B, fB = C, fC
	}
	return math.Exp(A / 2)
}

// Update applies one rating period with zero or more outcomes.
func Update(r Rating, outcomes []Outcome) Rating {
	mu := (r.Rating - initialR) / scale
	phi := r.Deviation / scale
	sigma := r.Volatility
	if len(outcomes) == 0 {
		phiStar := math.Sqrt(phi*phi + sigma*sigma)
		return Rating{
			Rating:     initialR + scale*mu,
			Deviation:  scale * phiStar,
			Volatility: sigma,
		}
	}
	sumE := 0.0
	vInv := 0.0
	for _, o := range outcomes {
		muJ := (o.Opponent.Rating - initialR) / scale
		phiJ := o.Opponent.Deviation / scale
		if phiJ <= 0 {
			phiJ = epsilon
		}
		gJ := g(phiJ)
		eJ := expected(mu, muJ, gJ)
		sumE += gJ * (o.Score - eJ)
		vInv += gJ * gJ * eJ * (1 - eJ)
	}
	if vInv < epsilon {
		vInv = epsilon
	}
	v := 1 / vInv
	delta := v * sumE
	sigmaPrime := updateVolatility(sigma, delta, phi, v)
	phiStar := math.Sqrt(phi*phi + sigmaPrime*sigmaPrime)
	den := 1/(phiStar*phiStar) + 1/v
	phiPrime := 1 / math.Sqrt(den)
	muPrime := mu + phiPrime*phiPrime*sumE
	return Rating{
		Rating:     initialR + scale*muPrime,
		Deviation:  scale * phiPrime,
		Volatility: sigmaPrime,
	}
}

// Service keeps independent ratings per variant.
type Service struct {
	mu      sync.RWMutex
	ratings map[string]Rating
}

func NewService() *Service {
	return &Service{ratings: make(map[string]Rating)}
}

func (s *Service) Get(variant string) Rating {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r, ok := s.ratings[variant]; ok {
		return r
	}
	return New()
}

func (s *Service) Record(variant string, outcomes []Outcome) Rating {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.ratings[variant]
	if !ok {
		current = New()
	}
	updated := Update(current, outcomes)
	s.ratings[variant] = updated
	return updated
}
