package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"gopkg.in/gomail.v2"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Server struct {
		Port           int    `yaml:"port"`
		RoutePrefix    string `yaml:"route_prefix"`
		InvitePassword string `yaml:"invite_password"`
	} `yaml:"server"`
	Mail struct {
		Enabled  bool   `yaml:"enabled"`
		Port     int    `yaml:"port"`
		Host     string `yaml:"host"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
		Protocol string `yaml:"protocol"`
		SSL      bool   `yaml:"ssl"`
	} `yaml:"mail"`
	Log struct {
		Enabled  bool   `yaml:"enabled"`
		FilePath string `yaml:"file_path"`
	} `yaml:"log"`
}

type Invitation struct {
	ID           string    `json:"id"`
	Inviter      string    `json:"inviter"`
	Name         string    `json:"name"`
	Time         string    `json:"time"`
	Location     string    `json:"location"`
	Receivers    string    `json:"receivers"`
	ExpiresAt    time.Time `json:"expires_at"`
	Status       string    `json:"status"` // pending, confirmed, expired
	CreatedAt    time.Time `json:"created_at"`
	EmailEnabled bool      `json:"email_enabled"` // 邮件功能是否启用（密码验证通过）
}

var (
	config      Config
	invitations = make(map[string]*Invitation)
	mu          sync.RWMutex
)

func loadConfig() error {
	data, err := os.ReadFile("config.yaml")
	if err != nil {
		return err
	}
	return yaml.Unmarshal(data, &config)
}

func generateID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)[:20]
}

func logMessage(operation, params string) {
	if !config.Log.Enabled {
		return
	}

	logEntry := fmt.Sprintf("[%s] %s - %s\n",
		time.Now().Format("2006-01-02 15:04:05"),
		operation,
		params)

	file, err := os.OpenFile(config.Log.FilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("Failed to open log file: %v\n", err)
		return
	}
	defer file.Close()

	if _, err := file.WriteString(logEntry); err != nil {
		fmt.Printf("Failed to write log: %v\n", err)
	}
}

func logInvitation(inv *Invitation) {
	if !config.Log.Enabled {
		return
	}

	invData, err := json.Marshal(inv)
	if err != nil {
		fmt.Printf("Failed to marshal invitation: %v\n", err)
		return
	}

	logEntry := fmt.Sprintf("[%s] INVITATION_CREATED - %s\n",
		time.Now().Format("2006-01-02 15:04:05"),
		string(invData))

	file, err := os.OpenFile(config.Log.FilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("Failed to open log file: %v\n", err)
		return
	}
	defer file.Close()

	if _, err := file.WriteString(logEntry); err != nil {
		fmt.Printf("Failed to write log: %v\n", err)
	}
}

func sendEmail(to []string, subject, htmlBody string) error {
	if !config.Mail.Enabled {
		logMessage("EMAIL_SKIP", fmt.Sprintf("原因：邮件功能已禁用"))
		return nil
	}

	if config.Mail.Username == "" || config.Mail.Password == "" {
		logMessage("EMAIL_SKIP", fmt.Sprintf("原因：邮箱配置未完成"))
		return nil
	}

	if len(to) == 0 {
		logMessage("EMAIL_FAILED", "错误：收件人列表为空")
		return fmt.Errorf("收件人列表为空")
	}

	from := config.Mail.Username
	toStr := strings.Join(to, ",")
	logMessage("EMAIL_SEND", fmt.Sprintf("收件人=%s, 发件人=%s, 主题=%s, SSL=%v", toStr, from, subject, config.Mail.SSL))

	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", to...)
	m.SetHeader("Subject", subject)
	m.SetBody("text/html", htmlBody)

	d := gomail.NewDialer(config.Mail.Host, config.Mail.Port, config.Mail.Username, config.Mail.Password)
	d.SSL = config.Mail.SSL

	if err := d.DialAndSend(m); err != nil {
		logMessage("EMAIL_FAILED", fmt.Sprintf("收件人=%s, 发件人=%s, 主题=%s, 错误=%v", toStr, from, subject, err))
		return err
	}

	logMessage("EMAIL_SUCCESS", fmt.Sprintf("收件人=%s, 发件人=%s, 主题=%s", toStr, from, subject))
	return nil
}

func generateHTMLEmail(inviter, name, timeStr, locationStr string) string {
	html := `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>相亲邀约确认通知</title>
    <style>
        body {
            font-family: 'Microsoft YaHei', Arial, sans-serif;
            background: linear-gradient(135deg, #f5f7fa 0%%, #e4e8ec 100%%);
            margin: 0;
            padding: 40px 20px;
        }
        .email-container {
            max-width: 600px;
            margin: 0 auto;
            background: #ffffff;
            border-radius: 12px;
            box-shadow: 0 10px 40px rgba(0,0,0,0.1);
            overflow: hidden;
        }
        .header-box {
            margin: 30px;
            border: 2px solid #667eea;
            padding: 5px;
            text-align: center;
            border-radius: 8px;
        }
        .header-inner {
            border: 1px solid #667eea;
            padding: 30px 20px;
            border-radius: 6px;
        }
        .header-title {
            font-size: 26px;
            font-weight: bold;
            color: #333;
            margin-bottom: 10px;
            letter-spacing: 4px;
        }
        .header-subtitle {
            font-size: 14px;
            color: #888;
            letter-spacing: 2px;
        }
        .content {
            padding: 0 30px 30px;
        }
        .info-card {
            background: linear-gradient(135deg, #fafbfc 0%%, #f0f4f8 100%%);
            border-radius: 8px;
            padding: 25px;
            margin-bottom: 25px;
        }
        .info-row {
            display: flex;
            margin-bottom: 20px 0;
        }
        .info-label {
            width: 90px;
            color: #6b7280;
            font-size: 14px;
        }
        .info-value {
            flex: 1;
            color: #1f2937;
            font-size: 16px;
            font-weight: 600;
        }
        .divider {
            height: 1px;
            background: linear-gradient(90deg, transparent, #d1d5db, transparent);
            margin: 25px 0;
        }
        .message {
            text-align: center;
            font-size: 16px;
            color: #374151;
            line-height: 1.8;
            margin-bottom: 30px 0;
        }
        .footer {
            background: #f9fafb;
            padding: 25px;
            text-align: center;
            color: #9ca3af;
            font-size: 12px;
        }
        .success-badge {
            display: inline-block;
            background: linear-gradient(135deg, #10b981 0%%, #059669 100%%);
            color: white;
            padding: 8px 20px;
            border-radius: 20px;
            font-weight: bold;
            margin-bottom: 20px 0;
        }
    </style>
</head>
<body>
    <div class="email-container">
        <div class="header-box">
            <div class="header-inner">
                <div class="header-title">【相亲邀约】</div>
                <div class="header-subtitle">CONFIRMATION OF DATE INVITATION</div>
            </div>
        </div>
        <div class="content">
            <div class="info-card">
                <div class="success-badge">邀约已确认</div>
                <div class="divider"></div>
                <div class="info-row">
                    <span class="info-label">受邀人</span>
                    <span class="info-value">%s</span>
                </div>
                <div class="info-row">
                    <span class="info-label">邀请人</span>
                    <span class="info-value">%s</span>
                </div>
                <div class="divider"></div>
                <div class="info-row">
                    <span class="info-label">见面时间</span>
                    <span class="info-value">%s</span>
                </div>
                <div class="info-row">
                    <span class="info-label">见面地点</span>
                    <span class="info-value">%s</span>
                </div>
            </div>
            <div class="message">
                请准时赴约，祝您有一个愉快的见面！
            </div>
        </div>
        <div class="footer">
            <p>此邮件由相亲邀约系统自动发送，请勿回复</p>
        </div>
    </div>
</body>
</html>`
	return fmt.Sprintf(html, name, inviter, timeStr, locationStr)
}

func createInvitation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	// 读取请求体并打印用于调试
	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "读取请求失败"})
		return
	}
	log.Printf("接收到的请求数据: %s", string(body))

	var req struct {
		Inviter        string `json:"inviter"`
		Name           string `json:"name"`
		Time           string `json:"time"`
		Location       string `json:"location"`
		Receivers      string `json:"receivers"`
		InvitePassword string `json:"invite_password"`
		ExpiresAt      string `json:"expires_at"`
	}

	if err := json.Unmarshal(body, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "无效的请求数据: " + err.Error()})
		return
	}

	log.Printf("解析后的数据: inviter=%s, name=%s, time=%s, location=%s, invite_password=%s, expires_at=%s",
		req.Inviter, req.Name, req.Time, req.Location, req.InvitePassword, req.ExpiresAt)

	inviter := req.Inviter
	name := req.Name
	timeVal := req.Time
	location := req.Location
	receivers := req.Receivers
	invitePassword := req.InvitePassword
	expiresAtStr := req.ExpiresAt

	if inviter == "" || name == "" || timeVal == "" || location == "" || expiresAtStr == "" {
		var missing []string
		if inviter == "" {
			missing = append(missing, "inviter")
		}
		if name == "" {
			missing = append(missing, "name")
		}
		if timeVal == "" {
			missing = append(missing, "time")
		}
		if location == "" {
			missing = append(missing, "location")
		}
		if expiresAtStr == "" {
			missing = append(missing, "expires_at")
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "缺少必填字段: " + strings.Join(missing, ", ")})
		return
	}

	// 解析过期时间
	expiresAt, err := time.ParseInLocation("2006-01-02T15:04:05", expiresAtStr, time.Local)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "无效的日期时间格式"})
		return
	}

	// 验证过期时间不能早于当前时间
	if expiresAt.Before(time.Now()) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "过期时间不能早于当前时间"})
		return
	}

	// 验证邀请密码，决定是否启用邮件功能
	emailEnabled := false
	if invitePassword != "" && invitePassword == config.Server.InvitePassword {
		emailEnabled = true
		log.Printf("邀请密码验证通过，启用邮件功能")
	} else if invitePassword != "" {
		log.Printf("邀请密码验证失败，不启用邮件功能")
	}

	id := generateID()
	inv := &Invitation{
		ID:           id,
		Inviter:      inviter,
		Name:         name,
		Time:         timeVal,
		Location:     location,
		Receivers:    receivers,
		ExpiresAt:    expiresAt,
		Status:       "pending",
		CreatedAt:    time.Now(),
		EmailEnabled: emailEnabled,
	}

	mu.Lock()
	invitations[id] = inv
	mu.Unlock()

	logInvitation(inv)
	logMessage("CREATE_INVITATION", fmt.Sprintf("id=%s, inviter=%s, name=%s, time=%s, location=%s", id, inviter, name, timeVal, location))

	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":  id,
		"url": fmt.Sprintf("http://%s%s/invite/%s", r.Host, config.Server.RoutePrefix, id),
	})
}

// 辅助函数：从带前缀的路径中提取 ID
func extractIDFromPath(path string) (string, bool) {
	parts := strings.Split(path, "/")

	// 找到 "invite" 在路径中的位置
	inviteIndex := -1
	for i, part := range parts {
		if part == "invite" {
			inviteIndex = i
			break
		}
	}

	// 确保 "invite" 后面有 ID
	if inviteIndex != -1 && inviteIndex+1 < len(parts) {
		return parts[inviteIndex+1], true
	}

	return "", false
}

func getInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := extractIDFromPath(r.URL.Path)
	if !ok {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}

	logMessage("GET_INVITATION", fmt.Sprintf("id=%s", id))

	mu.RLock()
	inv, exists := invitations[id]
	mu.RUnlock()

	if !exists {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "邀请函不存在"})
		return
	}

	if inv.Status == "pending" && time.Now().After(inv.ExpiresAt) {
		mu.Lock()
		inv.Status = "expired"
		mu.Unlock()
	}

	data := map[string]interface{}{
		"ID":          inv.ID,
		"Inviter":     inv.Inviter,
		"Name":        inv.Name,
		"Time":        inv.Time,
		"Location":    inv.Location,
		"Status":      inv.Status,
		"ExpiresAt":   inv.ExpiresAt.Format("2006-01-02 15:04:05"),
		"RoutePrefix": config.Server.RoutePrefix,
	}

	tmpl := template.Must(template.ParseFiles("static/invite.html"))
	tmpl.Execute(w, data)
}

func respondInvitation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request"})
		return
	}

	logMessage("RESPOND_INVITATION", fmt.Sprintf("id=%s, action=%s", req.ID, req.Action))

	mu.Lock()
	inv, exists := invitations[req.ID]
	if !exists {
		mu.Unlock()
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "邀请函不存在"})
		return
	}

	if inv.Status != "pending" {
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "error",
			"message": "邀请函已失效",
		})
		return
	}

	if time.Now().After(inv.ExpiresAt) {
		inv.Status = "expired"
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "error",
			"message": "邀请函已过期",
		})
		return
	}

	if req.Action == "disagree" {
		mu.Unlock()
		logMessage("INVITATION_DISAGREE", fmt.Sprintf("id=%s, inviter=%s, name=%s", req.ID, inv.Inviter, inv.Name))
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "success",
			"message": "再考虑一下吧～",
		})
		return
	}

	if req.Action == "agree" {
		inv.Status = "confirmed"
		mu.Unlock()

		logMessage("INVITATION_AGREE", fmt.Sprintf("id=%s, inviter=%s, name=%s", req.ID, inv.Inviter, inv.Name))

		var receiverList []string
		if inv.Receivers != "" {
			receiverList = strings.Split(inv.Receivers, ",")
			for i := range receiverList {
				receiverList[i] = strings.TrimSpace(receiverList[i])
			}
		}

		subject := "相亲邀约确认通知"
		htmlBody := generateHTMLEmail(inv.Inviter, inv.Name, inv.Time, inv.Location)

		if len(receiverList) > 0 && inv.EmailEnabled {
			log.Printf("邮件功能已启用，开始发送邮件")
			go sendEmail(receiverList, subject, htmlBody)
		} else if len(receiverList) > 0 {
			log.Printf("邮件功能未启用（密码未验证），不发送邮件")
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "success",
			"message": "邀约确认成功！",
		})
		return
	}

	mu.Unlock()
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{"error": "无效操作"})
}

func apiGetInvitation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	id, ok := extractIDFromPath(r.URL.Path)
	if !ok {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}

	mu.RLock()
	inv, exists := invitations[id]
	mu.RUnlock()

	if !exists {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "邀请函不存在"})
		return
	}

	if inv.Status == "pending" && time.Now().After(inv.ExpiresAt) {
		mu.Lock()
		inv.Status = "expired"
		mu.Unlock()
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":         inv.ID,
		"inviter":    inv.Inviter,
		"name":       inv.Name,
		"time":       inv.Time,
		"location":   inv.Location,
		"status":     inv.Status,
		"expires_at": inv.ExpiresAt.Format("2006-01-02 15:04:05"),
	})
}

// 辅助函数：构建带前缀的路由路径
func buildPath(path string) string {
	if config.Server.RoutePrefix == "" {
		return path
	}
	return config.Server.RoutePrefix + path
}

func main() {
	if err := loadConfig(); err != nil {
		fmt.Println("加载配置文件失败:", err)
		os.Exit(1)
	}

	fmt.Printf("配置加载完成\n")
	fmt.Printf("  - 服务端口: %d\n", config.Server.Port)
	fmt.Printf("  - 路由前缀: %s\n", config.Server.RoutePrefix)
	fmt.Printf("  - SMTP主机: %s, 端口: %d, SSL: %v\n",
		config.Mail.Host, config.Mail.Port, config.Mail.SSL)

	// 注册静态资源路由
	staticPath := buildPath("/static/")
	fs := http.FileServer(http.Dir("static"))
	http.Handle(staticPath, http.StripPrefix(staticPath, fs))

	// 注册 API 路由
	http.HandleFunc(buildPath("/api/create"), createInvitation)
	http.HandleFunc(buildPath("/api/invite/"), apiGetInvitation)
	http.HandleFunc(buildPath("/api/respond"), respondInvitation)

	// 注册页面路由
	http.HandleFunc(buildPath("/invite/"), getInvitation)
	http.HandleFunc(buildPath("/"), func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == buildPath("/") {
			data := map[string]interface{}{
				"RoutePrefix": config.Server.RoutePrefix,
			}
			tmpl := template.Must(template.ParseFiles("static/index.html"))
			tmpl.Execute(w, data)
		}
	})

	addr := fmt.Sprintf(":%d", config.Server.Port)
	fmt.Printf("相亲邀约函系统已启动 %s\n", addr)
	http.ListenAndServe(addr, nil)
}
