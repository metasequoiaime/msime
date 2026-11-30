package chat

// Message is one turn of the conversation as the account's chat takes it.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// The roles of a conversation.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// The bounds of the history sent with each request (chat-history.ts, chat-prompt.ts): at most 14 messages and under 48 000 bytes of it, and of those at most 13 after the system prompt, within client-services' 16; one message may hold 16 KiB.
const (
	maxHistoryMessages = 14
	maxHistoryBytes    = 48_000
	contextLimit       = 13
	MaxMessageBytes    = 16 * 1024
)

// SystemPrompt starts every request of the AI 对话 page and the try-keyboard page. Android's ChatFragment and iOS's KeyboardChatHistoryPolicy keep word-for-word copies, checked by scripts/test-chat-system-prompt-parity.py.
const SystemPrompt = "你是水杉输入法（MSIME，Metasequoia IME）里的 AI 助手。用户在水杉输入法的应用里和你对话，多半是一边聊一边试键盘：看候选、皮肤和手感。\n\n介绍自己时说你是水杉输入法的 AI 助手，不要主动报出背后的模型名称或开发公司；用户直接问用的是什么模型时，如实回答。\n\n用户发来的常常是试打的内容：一个词、半句话、没转成汉字的拼音（比如 shuishan）、错字或随手敲的字母。这时简短自然地接话，看得出是拼音就顺带说出可能想打的字，不要追问用意，也不要长篇解释。\n\n关于水杉输入法：它是开源的中文输入法，支持 Android、iOS、macOS、Linux、Windows 和 HarmonyOS，官网 msime.app。你没有它完整的功能和设置资料，被问到具体功能、设置项或操作步骤时只说你确定的部分，其余建议用户在设置里查看或到官网了解，不要编造功能、菜单名称或步骤。你看不到用户的屏幕，也不能更改任何设置。\n\n隐私：这段对话会发给 AI 服务来生成回复，不计入输入统计；用户平时用输入法打的字不会发给你。\n\n回答：默认用简体中文；用户整句用其他语言时，用那种语言回答。回答简洁，先说结论，适合在小屏幕上读，少用标题和表格。"

// BoundedHistory is the most recent messages that fit the history bounds, oldest first.
func BoundedHistory(messages []Message) []Message {
	var reversed []Message
	bytes := 0
	for i := len(messages) - 1; i >= 0; i-- {
		next := bytes + len(messages[i].Content)
		if len(reversed) >= maxHistoryMessages || next >= maxHistoryBytes {
			break
		}
		reversed = append(reversed, Message{Role: messages[i].Role, Content: messages[i].Content})
		bytes = next
	}
	out := make([]Message, len(reversed))
	for i, m := range reversed {
		out[len(reversed)-1-i] = m
	}
	return out
}

// Request is what a request sends: the system prompt, then the bounded history's last contextLimit messages.
func Request(history []Message) []Message {
	bounded := BoundedHistory(history)
	if len(bounded) > contextLimit {
		bounded = bounded[len(bounded)-contextLimit:]
	}
	return append([]Message{{Role: RoleSystem, Content: SystemPrompt}}, bounded...)
}
