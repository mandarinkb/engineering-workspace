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
	cleaned = strings.TrimSpace(cleaned)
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
