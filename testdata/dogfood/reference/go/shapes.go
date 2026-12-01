// Package reference is a small workspace lspdev checks gopls against.
package reference

import (
	"fmt"
	"math"
)

// Shape has an area.
type Shape interface {
	Area() float64
}

// Circle is a round shape.
type Circle struct {
	Radius float64
}

// Area returns the area of the circle.
func (c Circle) Area() float64 {
	return math.Pi * c.Radius * c.Radius
}

// Rect is a rectangle.
type Rect struct {
	Width, Height float64
}

// Area returns the area of the rectangle.
func (r Rect) Area() float64 {
	return r.Width * r.Height
}

// Total sums the areas of shapes.
func Total(shapes ...Shape) float64 {
	var sum float64
	for _, s := range shapes {
		sum += s.Area()
	}
	return sum
}

// Describe names a shape and its area.
func Describe(s Shape) string {
	return fmt.Sprintf("%T with area %.2f", s, s.Area())
}
