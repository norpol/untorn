// Fixed compiler probes for the size fields of a Go slice.
package probes

var Items []int

func Reslice(n int)       { Items = Items[:n] }
func Replace(other []int) { Items = other }
func Add(item int)        { Items = append(Items, item) }
