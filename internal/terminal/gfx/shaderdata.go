package gfx

import "slices"

type ShaderData struct {
	Arrays []ShaderArray
	Rev    uint32
	Shape  uint32
}

type ShaderArray struct {
	Name   string
	Values []float32
	Rev    uint32
}

func (d *ShaderData) SetArray(name string, values []float32) {
	i, found := slices.BinarySearchFunc(d.Arrays, name, func(a ShaderArray, name string) int {
		switch {
		case a.Name < name:
			return -1
		case a.Name > name:
			return 1
		}
		return 0
	})
	if found && slices.Equal(d.Arrays[i].Values, values) {
		return
	}
	d.Rev++
	if !found {
		d.Arrays = slices.Insert(d.Arrays, i, ShaderArray{Name: name})
		d.Shape++
	}
	d.Arrays[i].Values, d.Arrays[i].Rev = values, d.Rev
}
