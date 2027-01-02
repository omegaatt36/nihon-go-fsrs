package main

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

const vowels = "aeiou"

func englishForms(word string) []course.WordForm {
	head, rest, phrase := strings.Cut(word, " ")
	if phrase {
		rest = " " + rest
	}
	forms := []course.WordForm{{Text: word}}
	add := func(name string, heads ...string) {
		for _, h := range heads {
			forms = append(forms, course.WordForm{Text: h + rest, Name: name})
		}
	}
	if len(head) < 2 {
		return forms
	}
	stem, last := head[:len(head)-1], head[len(head)-1:]
	consonantY := last == "y" && !strings.Contains(vowels, stem[len(stem)-1:])
	add("s", head+"s", head+"es")
	add("ing", head+"ing", head+last+"ing")
	if last == "e" {
		add("ing", stem+"ing")
	}
	if consonantY {
		add("s", stem+"ies")
	}
	if past, irregular := irregularPastOf(head); irregular {
		add("past", past)
		return forms
	}
	add("past", head+"ed", head+last+"ed")
	if last == "e" {
		add("past", head+"d")
	}
	if consonantY {
		add("past", stem+"ied")
	}
	return forms
}

func irregularPastOf(verb string) (string, bool) {
	for _, item := range irregularPast.Items {
		if item.Key == verb {
			return item.Answer, true
		}
	}
	return "", false
}
