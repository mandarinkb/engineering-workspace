package temporal

import (
	"regexp"
	"strings"

	wfdomain "bop/internal/domain/workflow"
)

var (
	// หัวข้อที่ SDK แปะหน้าข้อความ error ของ activity: "activity error (type: RunStep, scheduledEventID: 11,
	// startedEventID: 12, identity: 1@host@): " — ข้อมูลภายในของ Temporal ที่คนอ่านไม่ได้ประโยชน์
	activityErrorPrefix = regexp.MustCompile(`(?s)^activity error \(type: [^,)]*, scheduledEventID: \d+, startedEventID: \d+, identity: .*?\): `)
	// ส่วนต่อท้ายของ ApplicationError: " (type: wrapError, retryable: true)" (ซ้อนกันได้เมื่อมีสาเหตุ)
	applicationErrorMarker = regexp.MustCompile(` \(type: [^,)]+, retryable: (?:true|false)\)`)
)

// humanizeError ตัดข้อมูลภายในของ Temporal ออกจากข้อความ error ของ Step ให้เหลือสาเหตุจริง
// (เช่น `dial tcp: connection refused`) — ทำที่ชั้นอ่านผลของ Run ไม่แก้ในตัว workflow เพื่อไม่แตะตัวรันเดิม
// ที่ต้อง replay ได้ ข้อความที่ไม่ตรงรูปแบบคืนเดิม และถ้าตัดแล้วไม่เหลืออะไรคืนข้อความเดิม
func humanizeError(msg string) string {
	cleaned := activityErrorPrefix.ReplaceAllString(msg, "")
	cleaned = applicationErrorMarker.ReplaceAllString(cleaned, "")
	cleaned = dropRepeatedCauses(strings.TrimSpace(cleaned))
	if cleaned == "" {
		return msg
	}
	return cleaned
}

// humanizeStepErrors ใช้ humanizeError กับ error ของทุก Step (ไม่แตะ field อื่น) คืน slice เดิมที่แก้แล้ว
func humanizeStepErrors(steps []wfdomain.StepResult) []wfdomain.StepResult {
	for i := range steps {
		if steps[i].Error != "" {
			steps[i].Error = humanizeError(steps[i].Error)
		}
	}
	return steps
}

// dropRepeatedCauses ตัดสาเหตุที่ถูกต่อซ้ำ: error ที่ห่อกันหลายชั้นถูกพิมพ์เป็น "ข้อความ: สาเหตุ1: สาเหตุ2 …" โดยที่
// แต่ละชั้นเป็นส่วนท้ายของชั้นก่อนหน้าทั้งหมด (เช่น `dial tcp: connect: refused: connect: refused: refused`)
// ตัดส่วนท้าย ": X" ออกถ้า X เป็นส่วนท้ายของข้อความก่อนหน้าอยู่แล้ว ทำซ้ำจนไม่มีอะไรให้ตัด
func dropRepeatedCauses(msg string) string {
	for {
		trimmed, ok := dropOneRepeatedCause(msg)
		if !ok {
			return msg
		}
		msg = trimmed
	}
}

func dropOneRepeatedCause(msg string) (string, bool) {
	const sep = ": "
	// ลองส่วนท้ายที่ยาวที่สุดก่อน (เริ่มจาก ": " ตัวซ้ายสุด) เพื่อตัดชั้นนอกสุดของโซ่ก่อน
	for from := 0; ; {
		i := strings.Index(msg[from:], sep)
		if i < 0 {
			return msg, false
		}
		i += from
		tail := msg[i+len(sep):]
		if head := msg[:i]; tail != "" && strings.HasSuffix(head, tail) {
			return head, true
		}
		from = i + len(sep)
	}
}
