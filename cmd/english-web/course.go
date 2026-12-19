package main

// sampleCourse is an original two-lesson English course for Mandarin
// speakers, written for this prototype and taken from no textbook. The
// course file keeps the Japanese app's field names: ja holds the English
// text, kana its IPA and zh its meaning.
const sampleCourse = `{"book":"Everyday English (sample)","lessons":[
 {"lesson":1,"title":"Meeting people",
  "words":[
   {"ja":"name","kana":"neɪm","zh":"名字","pos":"noun"},
   {"ja":"student","kana":"ˈstuː.dənt","zh":"學生","pos":"noun"},
   {"ja":"teacher","kana":"ˈtiː.tʃɚ","zh":"老師","pos":"noun"},
   {"ja":"friend","kana":"frend","zh":"朋友","pos":"noun"},
   {"ja":"meet","kana":"miːt","zh":"認識；見面","pos":"verb"}],
  "examples":[
   {"ja":"My name is Lin.","zh":"我的名字是林。"},
   {"ja":"I am a student.","zh":"我是學生。"},
   {"ja":"He is my teacher.","zh":"他是我的老師。"},
   {"ja":"She is my friend.","zh":"她是我的朋友。"},
   {"ja":"Nice to meet you.","zh":"很高興認識你。"},
   {"ja":"Where are you from?","zh":"你從哪裡來？"}],
  "dialogue":[
   {"speaker":"Mei","ja":"Hi, I'm Mei. What's your name?","zh":"嗨，我是小美。你叫什麼名字？"},
   {"speaker":"Tom","ja":"I'm Tom. Nice to meet you.","zh":"我是 Tom。很高興認識你。"},
   {"speaker":"Mei","ja":"Nice to meet you too.","zh":"我也很高興認識你。"}]},
 {"lesson":2,"title":"At the café",
  "words":[
   {"ja":"coffee","kana":"ˈkɑː.fi","zh":"咖啡","pos":"noun"},
   {"ja":"tea","kana":"tiː","zh":"茶","pos":"noun"},
   {"ja":"water","kana":"ˈwɑː.t̬ɚ","zh":"水","pos":"noun"},
   {"ja":"want","kana":"wɑːnt","zh":"想要","pos":"verb"},
   {"ja":"please","kana":"pliːz","zh":"請","pos":"adverb"}],
  "examples":[
   {"ja":"I want a coffee, please.","zh":"我想要一杯咖啡，麻煩了。"},
   {"ja":"Do you want tea?","zh":"你想要茶嗎？"},
   {"ja":"Can I have some water?","zh":"可以給我一點水嗎？"},
   {"ja":"How much is it?","zh":"這個多少錢？"},
   {"ja":"For here or to go?","zh":"內用還是外帶？"},
   {"ja":"To go, please.","zh":"外帶，麻煩了。"}],
  "dialogue":[
   {"speaker":"Clerk","ja":"Hi! What would you like?","zh":"嗨！你想點什麼？"},
   {"speaker":"Lin","ja":"A coffee, please.","zh":"一杯咖啡，麻煩了。"},
   {"speaker":"Clerk","ja":"For here or to go?","zh":"內用還是外帶？"},
   {"speaker":"Lin","ja":"To go, please.","zh":"外帶，麻煩了。"}]}]}`
