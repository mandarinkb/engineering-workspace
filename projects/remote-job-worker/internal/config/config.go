// Package config อ่านค่าตั้งของ container จาก environment variable (12-factor) ให้ image เดียวกันใช้ได้ทุกที่
package config

import (
	"errors"
	"net/url"
	"strings"
)

// Config คือค่าตั้งทั้งหมดของ worker ตัวนี้
type Config struct {
	// TemporalAddress, Namespace: Temporal ที่ BOP ใช้ (ต้อง namespace เดียวกัน)
	TemporalAddress string
	Namespace       string
	// TaskQueue: คิวที่ worker นี้ดึงงาน ต้องตรงกับ task_queue ของ Job ที่ลงทะเบียนใน BOP
	TaskQueue string
	// BopURL, RegistrationToken, JobName: ใช้ลงทะเบียน Job ตัวเองใน BOP ตอนเริ่ม (ว่าง BopURL = ไม่ลงทะเบียน
	// ต้องไปเพิ่มใน dashboard เอง) ชื่อ Job คือค่า bot_name ที่ BOP ส่งมาใน Step
	BopURL            string
	RegistrationToken string
	JobName           string
}

// RegistrationEnabled บอกว่าจะลงทะเบียนตัวเองกับ BOP ตอนเริ่มหรือไม่
func (c Config) RegistrationEnabled() bool { return c.BopURL != "" }

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// Load อ่านค่าผ่านฟังก์ชัน get (os.Getenv ตอนใช้จริง) ค่าที่ไม่ถูกต้องคืน error ที่ไม่มีค่า token อยู่ในข้อความ
func Load(get func(string) string) (Config, error) {
	c := Config{
		TemporalAddress:   orDefault(get("TEMPORAL_ADDRESS"), "localhost:7233"),
		Namespace:         orDefault(get("TEMPORAL_NAMESPACE"), "default"),
		TaskQueue:         orDefault(get("TASK_QUEUE"), "external-job-queue"),
		BopURL:            strings.TrimRight(get("BOP_URL"), "/"),
		RegistrationToken: get("BOP_REGISTRATION_TOKEN"),
		JobName:           get("JOB_NAME"),
	}
	if c.BopURL == "" {
		return c, nil
	}
	u, err := url.Parse(c.BopURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, errors.New("BOP_URL must be an http or https URL")
	}
	if c.JobName == "" {
		return Config{}, errors.New("JOB_NAME is required when BOP_URL is set (it is the name this job registers under)")
	}
	if c.RegistrationToken == "" {
		return Config{}, errors.New("BOP_REGISTRATION_TOKEN is required when BOP_URL is set")
	}
	return c, nil
}
