package main

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
)

var workScenes = []roleplay.Scenario{
	{
		ID:      "work_intro",
		Partner: "a friendly colleague from another team",
		Setting: "The learner's first day at a new company. The colleague comes over to their desk to say hello.",
		Goal:    "say their name, their role and what they will work on, and ask the colleague the same",
		Texts:   map[string]roleplay.SceneText{"zh-TW": {Title: "到職第一天", Goal: "介紹名字、職位和負責的工作，也問問對方"}},
	},
	{
		ID:      "daily_update",
		Partner: "the team lead who runs the daily meeting",
		Setting: "A short daily team meeting on a video call. It is the learner's turn to speak.",
		Goal:    "say what they finished yesterday, what they will do today and one thing that blocks them",
		Texts:   map[string]roleplay.SceneText{"zh-TW": {Title: "每日站會", Goal: "說昨天做完什麼、今天要做什麼，還有一件卡住的事"}},
	},
	{
		ID:      "ask_for_help",
		Partner: "an experienced teammate who is a little busy",
		Setting: "The office in the afternoon. The learner is stuck on a task and walks over to the teammate's desk.",
		Goal:    "ask whether the teammate has a minute, explain the problem and check that they understood the advice",
		Texts:   map[string]roleplay.SceneText{"zh-TW": {Title: "請同事幫忙", Goal: "問對方有沒有空、說明問題，再確認自己聽懂了建議"}},
	},
	{
		ID:      "schedule_meeting",
		Partner: "a colleague with a full calendar",
		Setting: "A phone call. The learner wants to talk about a project with the colleague this week.",
		Goal:    "suggest a time, find another one when the colleague is not free, and confirm the day and time",
		Texts:   map[string]roleplay.SceneText{"zh-TW": {Title: "約會議時間", Goal: "提議一個時間，對方沒空就換一個，最後確認日期和時間"}},
	},
	{
		ID:      "deadline_delay",
		Partner: "the learner's manager, who is calm but wants a clear answer",
		Setting: "A one-on-one meeting. The learner's task will not be ready on the promised day.",
		Goal:    "say that the task will be late, give the reason and propose a new date",
		Texts:   map[string]roleplay.SceneText{"zh-TW": {Title: "跟主管說會延期", Goal: "說明會晚交、原因是什麼，並提出新的日期"}},
	},
	{
		ID:      "customer_problem",
		Partner: "a customer whose order has not arrived",
		Setting: "A phone call to customer support. The customer is worried but polite.",
		Goal:    "apologize, ask for the details they need and say what will happen next",
		Texts:   map[string]roleplay.SceneText{"zh-TW": {Title: "處理客戶的問題", Goal: "先道歉，問清楚需要的資料，再說接下來會怎麼處理"}},
	},
}

var workTopics = map[string]practice.MissionTopic{
	"work_intro":       {Words: "colleague department introduce background experience position welcome onboarding", Pattern: "I'm in charge of …"},
	"daily_update":     {Words: "progress update blocker complete currently yesterday remaining stuck", Pattern: "I'm working on …"},
	"ask_for_help":     {Words: "clarify confusing explain example appreciate repeat guide detail", Pattern: "Could you help me with …?"},
	"schedule_meeting": {Words: "schedule reschedule available calendar invite conflict convenient confirm", Pattern: "Are you available on …?"},
	"deadline_delay":   {Words: "deadline delay extend unexpected cause affect estimate realistic", Pattern: "I need more time to …"},
	"customer_problem": {Words: "complaint refund deliver offer promise apologize urgent resolve", Pattern: "I'm sorry about …"},
}
