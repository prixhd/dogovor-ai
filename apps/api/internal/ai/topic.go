package ai

import (
	"regexp"
	"strings"
)

// OffTopicMarker is what the model answers to requests outside the service's
// topic (rule in TopicRule); the server replaces it with OffTopicMessage.
const OffTopicMarker = "[[OFFTOPIC]]"

// TopicRule goes into every system prompt.
const TopicRule = `Ты отвечаешь только на вопросы о российском праве, договорах и юридических документах, а также о работе сервиса договор.ai.
Если просьба на другую тему — написать или исправить программный код, решить математическую задачу или пример, написать стихи, рассказ или эссе не о праве, перевести текст, рассказать рецепт, анекдот, новости или общие сведения — ответь ровно строкой ` + OffTopicMarker + ` и больше ничего. Юридические вопросы с цифрами (неустойка, проценты, сроки, налоги) и договоры о программах или расчётах — это по теме.`

// OffTopicMessage explains the refusal to the person.
const OffTopicMessage = "Я помогаю только с российским правом и юридическими документами: договоры, трудовые отношения, аренда, купля-продажа, займы, доверенности, претензии, неустойка и проценты. " +
	"С программированием, математикой и другими темами помочь не могу. Опишите вашу ситуацию или задайте вопрос о документе."

// Go's \b only knows Latin letters: word starts are written as (^|\P{L}).
const ws = `(?:^|\P{L})`

// legalWords mark a request as possibly legal: then the cheap filter leaves
// the decision to the model. Stems start a word, except a few that also sit
// inside compounds (предоплата, процентов).
var legalWords = regexp.MustCompile(`(?i)` + ws + `(договор|контракт|соглашени|закон|прав[аоуе]|юрид|юрист|стать[яиюе]|ст\.\s*\d|тк(?:\P{L}|$)|гк(?:\P{L}|$)|кодекс|суд(?:\P{L}|$|а|е|ом|ы|еб)|иск(?:\P{L}|$|а|е|ом|и|ов)|претензи|неустойк|штраф|пен[яиюе](?:\P{L}|$)|аренд|наём|найм|трудов|работодател|работник|сотрудник|увол|отпуск|больничн|зарплат|долг|займ|заём|расписк|доверенност|наследств|собственност|сделк|поставк|подряд|исполнител|заказчик|арендатор|арендодател|покупател|продав|кредит|ипотек|алимент|развод|реквизит|инн(?:\P{L}|$)|огрн|подпис|пункт|услови|ответственност|гаранти|возврат|компенсац|ущерб|395)|оплат|процент|налог`)

// offTopicRequests are unmistakable requests outside the topic.
var offTopicRequests = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(напиши|написать|составь|сделай|исправь|покажи)\s+(мне\s+)?(код|программ|скрипт|функци|класс|sql|html|css|регулярк)`),
	regexp.MustCompile(`(?i)\b(python|javascript|typescript|java|c\+\+|c#|golang|php|ruby|kotlin|swift|rust|sql)\b|` + ws + `питон|на\s+go\b`),
	regexp.MustCompile(`(?i)(реши|решить|решите|вычисли|посчитай|найди)\s+(уравнени|задач|пример|интеграл|производн|предел|систему)`),
	regexp.MustCompile(`(?i)` + ws + `(интеграл|производн|уравнени|логарифм|синус|косинус|теорем[аы]\s+пифагора)`),
	regexp.MustCompile(`(?i)сколько\s+будет\s+[\d(]|^\s*[\d\s()+\-*/^.,=x×÷]+\??\s*$|\d+\s*[*/^×÷]\s*\d+`),
	regexp.MustCompile(`(?i)` + ws + `(стих|поэм|сочинени|эссе|сказк|анекдот|шутк|рецепт|гороскоп|погод)`),
	regexp.MustCompile(`(?i)` + ws + `(переведи|перевести|перевод)\s+(на|с)\s+\p{L}+(ий|ом)(?:\P{L}|$)`),
}

// ObviouslyOffTopic reports a request that is clearly outside the topic, so
// it can be refused without asking the model. Anything with legal words is
// left to the model (TopicRule), which sees the context.
func ObviouslyOffTopic(text string) bool {
	if legalWords.MatchString(text) {
		return false
	}
	for _, re := range offTopicRequests {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// markerWord is the marker without decoration: models write it as
// [[OFFTOPIC]], [OFFTOPIC], **OFFTOPIC** and so on.
const markerWord = "OFFTOPIC"

// markerBody strips what models put around the marker word.
func markerBody(s string) string {
	return strings.TrimLeft(strings.ToUpper(s), " \n\t[*`\"«'_")
}

// IsOffTopicReply reports a model answer that starts with the marker.
func IsOffTopicReply(s string) bool {
	return strings.HasPrefix(markerBody(s), markerWord)
}

// MayBecomeOffTopic reports whether a stream that begins with s could still
// turn out to be the marker: the server holds the stream back until it knows.
func MayBecomeOffTopic(s string) bool {
	b := markerBody(s)
	return len(s) < 24 && len(b) < len(markerWord) && strings.HasPrefix(markerWord, b)
}
