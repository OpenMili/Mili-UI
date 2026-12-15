package main

type setupLabels struct{ intro, host, port, path, user, password, repeat, https, domain string }

type setupModeLabels struct{ quick, custom, choice, https string }

var setupModes = map[string]setupModeLabels{
	"zh-CN": {"快速安装    自动识别 IP，随机生成端口、后缀和账号密码", "自定义      逐项设置，回车使用默认值", "选择安装方式", "申请 HTTPS 证书？需已解析的域名"},
	"zh-TW": {"快速安裝    自動偵測 IP，隨機產生連接埠、路徑和帳密", "自訂        逐項設定，按 Enter 使用預設值", "選擇安裝方式", "申請 HTTPS 憑證？需要已解析的網域"},
	"en-US": {"Quick setup    Detect IP and generate login details", "Custom setup   Choose address, port, path and credentials", "Setup mode", "Request HTTPS for a domain pointing here?"},
	"ja-JP": {"かんたん設定    IP を検出し、ログイン情報を生成", "カスタム設定    アドレスとログイン情報を指定", "設定方法", "このサーバー用の HTTPS 証明書を申請しますか？"},
	"ko-KR": {"빠른 설치    IP 감지 및 로그인 정보 자동 생성", "사용자 지정    주소와 로그인 정보 설정", "설치 방식", "도메인에 HTTPS 인증서를 신청할까요?"},
	"ru-RU": {"Быстро    Определить IP и создать данные для входа", "Вручную   Указать адрес и данные для входа", "Режим установки", "Запросить HTTPS для вашего домена?"},
	"es-ES": {"Rápida    Detectar IP y generar datos de acceso", "Manual    Elegir dirección, puerto, ruta y credenciales", "Modo de instalación", "¿Solicitar HTTPS para un dominio que apunte al servidor?"},
}

var setupTranslations = map[string]setupLabels{
	"zh-CN": {"首次设置    按回车使用默认值", "1/6  服务器地址    域名或 IP，回车检测公网地址", "2/6  面板端口      回车随机选择空闲端口", "3/6  网址后缀      如 /myadmin，回车随机", "4/6  管理员账号    回车随机生成", "5/6  管理员密码    输入时隐藏，回车生成 14 位密码", "     再次输入密码", "6/6  申请 HTTPS 证书？需域名已解析到本机 [y/N]", "     域名（回车跳过）"},
	"zh-TW": {"首次設定 · 按 Enter 使用預設值，完成後請儲存登入資訊。", "1/6 伺服器網域或 IP（自動偵測）", "2/6 面板連接埠（隨機）", "3/6 網址後綴，例如 /myadmin（隨機）", "4/6 管理員帳號（隨機）", "5/6 密碼（隱藏輸入，直接按 Enter 隨機產生）", "    再次輸入密碼", "6/6 自動申請 HTTPS 憑證？需要已解析的網域 [y/N]", "    請輸入已解析的網域（按 Enter 跳過）"},
	"en-US": {"First setup · Press Enter for defaults. Save your login details at the end.", "1/6 Server domain or IP (auto-detect)", "2/6 Panel port (random free port)", "3/6 Login path such as /myadmin (random)", "4/6 Administrator username (random)", "5/6 Password (hidden, Enter to generate)", "    Repeat password", "6/6 Request an HTTPS certificate for a domain pointing here? [y/N]", "    Domain pointing to this server (Enter to skip)"},
	"ja-JP": {"初期設定 · Enter で既定値を使用します。最後にログイン情報を保存してください。", "1/6 ドメインまたは IP（自動）", "2/6 ポート（ランダム）", "3/6 ログインパス（ランダム）", "4/6 管理者名（ランダム）", "5/6 パスワード（非表示、Enter で生成）", "    もう一度入力", "6/6 このサーバー用の HTTPS 証明書を申請しますか？ [y/N]", "    設定済みのドメイン（Enter でスキップ）"},
	"ko-KR": {"처음 설정 · Enter로 기본값을 사용하세요. 로그인 정보를 저장하세요.", "1/6 도메인 또는 IP (자동)", "2/6 포트 (무작위)", "3/6 로그인 경로 (무작위)", "4/6 관리자 계정 (무작위)", "5/6 비밀번호 (숨김, Enter로 생성)", "    비밀번호 확인", "6/6 HTTPS 인증서를 신청할까요? [y/N]", "    도메인 (Enter로 건너뛰기)"},
	"ru-RU": {"Первый запуск · Enter оставляет значения по умолчанию. Сохраните данные для входа.", "1/6 Домен или IP (автоматически)", "2/6 Порт (случайный)", "3/6 Путь входа (случайный)", "4/6 Имя администратора (случайное)", "5/6 Пароль (скрыт, Enter для генерации)", "    Повторите пароль", "6/6 Получить сертификат HTTPS? [y/N]", "    Домен сервера (Enter для пропуска)"},
	"es-ES": {"Configuración inicial · Pulsa Intro para usar los valores predeterminados. Guarda los datos de acceso.", "1/6 Dominio o IP (automático)", "2/6 Puerto (aleatorio)", "3/6 Ruta de acceso (aleatoria)", "4/6 Usuario administrador (aleatorio)", "5/6 Contraseña (oculta, Intro para generar)", "    Repite la contraseña", "6/6 ¿Solicitar certificado HTTPS? [y/N]", "    Dominio del servidor (Intro para omitir)"},
}
