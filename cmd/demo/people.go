package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

type employee struct {
	id, name, title, dept, location, started, email string
}

var (
	firstNames = []string{
		"Emily", "Michael", "Sarah", "David", "Jessica", "James", "Laura", "Daniel", "Rachel", "Kevin",
		"Megan", "Brian", "Amanda", "Jason", "Nicole", "Ryan", "Lauren", "Hannah", "Mark", "Stephanie",
		"Adam", "Rebecca", "Paul", "Olivia", "Andrew", "Katie", "Priya", "Carlos", "Mei", "Omar",
		"Sofia", "Diego", "Aisha", "Tomasz", "Ingrid", "Kenji", "Fatima", "Luis", "Anna", "Claire",
		"Sean", "Maria", "Jonathan", "Erin", "Ben", "Chloe", "Nathan", "Ruth", "Simon", "Leah",
		"Marcus", "Joanna", "Raj", "Elena", "Patrick", "Helen", "Tyler", "Alicia", "Gavin", "Nora",
	}
	lastNames = []string{
		"Patel", "Nguyen", "Brennan", "Kowalski", "Okafor", "Hernandez", "Lindqvist", "Mercer", "Tanaka", "Castillo",
		"Duffy", "Ramirez", "Sullivan", "Chen", "Fischer", "Novak", "Reyes", "Holloway", "Iyer", "Becker",
		"Lam", "Gallagher", "Whitfield", "Moreau", "Petrov", "Dunn", "Kim", "Haddad", "Barker", "Silva",
		"Mendez", "Abbott", "Delgado", "Osei", "Jansen", "Hayes", "Bishop", "Quinn", "Sato", "Andersson",
		"Brooks", "Pham", "Greer", "Rasmussen", "Kaur", "Doyle", "Murray", "Foster", "Wallace", "Carver",
		"Byrne", "Ahmed", "Lund", "Ferreira", "Nakamura", "Hale", "Romero", "Price", "Walsh", "Odom",
	}
	departments = []struct {
		name   string
		weight int
		titles []string
	}{
		{"Engineering", 26, []string{"Software Engineer", "Senior Software Engineer", "Staff Engineer", "Engineering Manager", "QA Engineer", "Site Reliability Engineer"}},
		{"Sales", 16, []string{"Account Executive", "Sales Development Rep", "Sales Manager", "Solutions Consultant"}},
		{"Customer Support", 14, []string{"Support Specialist", "Support Team Lead", "Technical Support Engineer"}},
		{"Operations", 9, []string{"Operations Analyst", "Facilities Coordinator", "Procurement Specialist", "Office Manager"}},
		{"Marketing", 8, []string{"Marketing Manager", "Content Writer", "Marketing Analyst", "Events Coordinator"}},
		{"Finance", 7, []string{"Accountant", "Financial Analyst", "Payroll Specialist", "Controller"}},
		{"Product", 7, []string{"Product Manager", "Senior Product Manager", "Product Analyst"}},
		{"People", 6, []string{"Recruiter", "HR Generalist", "People Partner", "Benefits Specialist"}},
		{"Design", 5, []string{"Product Designer", "UX Researcher", "Design Manager"}},
		{"Legal", 2, []string{"Counsel", "Paralegal", "Contracts Manager"}},
	}
	locations = []string{"Chicago", "Denver", "Austin", "Toronto", "Dublin", "Manchester", "Atlanta", "Remote"}
)

func makeEmployees(n int) []employee {
	r := rand.New(rand.NewPCG(7, 11))
	total := 0
	for _, d := range departments {
		total += d.weight
	}
	from := time.Date(2012, 1, 1, 0, 0, 0, 0, time.UTC)
	days := int(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC).Sub(from).Hours() / 24)
	seen := map[string]int{}
	out := make([]employee, n)
	for i := range out {
		f := firstNames[r.IntN(len(firstNames))]
		l := lastNames[r.IntN(len(lastNames))]
		pick := r.IntN(total)
		d := departments[0]
		for _, c := range departments {
			if pick < c.weight {
				d = c
				break
			}
			pick -= c.weight
		}
		handle := strings.ToLower(f + "." + l)
		seen[handle]++
		if k := seen[handle]; k > 1 {
			handle = fmt.Sprintf("%s%d", handle, k)
		}
		out[i] = employee{
			id:       fmt.Sprintf("E%05d", i+1),
			name:     f + " " + l,
			title:    d.titles[r.IntN(len(d.titles))],
			dept:     d.name,
			location: locations[r.IntN(len(locations))],
			started:  from.AddDate(0, 0, r.IntN(days)).Format("2006-01-02"),
			email:    handle + "@example.com",
		}
	}
	return out
}

func (e employee) field(key string) string {
	switch key {
	case "name":
		return e.name
	case "title":
		return e.title
	case "dept":
		return e.dept
	case "location":
		return e.location
	case "started":
		return e.started
	default:
		return e.id
	}
}

func (e employee) row() []string {
	return []string{e.id, e.name, e.title, e.dept, e.location, e.started}
}
