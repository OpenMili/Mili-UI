#!/bin/sh
# Mili-UI management menu
# OpenMili-VPN management menu
# Keep the legacy marker above so older installations can still remove this menu.
set -u

SINGBOX_VERSION="${SINGBOX_VERSION:-}"
INSTALL_DIR="${INSTALL_DIR:-/opt/openmili-vpn}"
CONFIG_DIR="${CONFIG_DIR:-/etc/openmili-vpn}"
SERVICE_NAME="openmili-panel"

C_RESET='\033[0m'
C_BOLD='\033[1m'
C_DIM='\033[2m'
C_RED='\033[31m'
C_GREEN='\033[32m'
C_YELLOW='\033[33m'
C_BLUE='\033[94m'
C_ACCENT='\033[95m'
C_CYAN='\033[36m'

if { [ ! -t 1 ] && [ "${MILI_COLOR:-0}" != 1 ]; } || [ -n "${NO_COLOR:-}" ] || [ "${TERM:-}" = dumb ]; then
  C_RESET='' C_BOLD='' C_DIM='' C_RED='' C_GREEN='' C_YELLOW='' C_BLUE='' C_CYAN='' C_ACCENT=''
fi

detect_arch() {
  case "$(uname -m 2>/dev/null || echo unknown)" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    i[3-6]86|x86) echo "386" ;;
    armv7l|armv7*) echo "armv7" ;;
    *) echo "unknown" ;;
  esac
}

detect_paths() {
  saved_panel="" saved_config="" saved_mirror=""
  if [ -r /etc/openmili-vpn/mili.paths ]; then
    saved_panel="$(sed -n '1p' /etc/openmili-vpn/mili.paths)"
    saved_config="$(sed -n '2p' /etc/openmili-vpn/mili.paths)"
    saved_mirror="$(sed -n '4p' /etc/openmili-vpn/mili.paths)"
  fi
  PANEL_BIN="${OPENMILI_BIN:-$saved_panel}"
  if [ -z "$PANEL_BIN" ]; then
    for cand in "${INSTALL_DIR}/openmili-panel" "/usr/local/bin/openmili-panel" "./bin/openmili-panel-linux-$(detect_arch)"; do
      if [ -x "$cand" ]; then PANEL_BIN="$cand"; break; fi
    done
    [ -z "$PANEL_BIN" ] && PANEL_BIN="$(command -v openmili-panel 2>/dev/null || true)"
  fi

  CONFIG_FILE="${OPENMILI_CONFIG:-$saved_config}"
  [ -z "$CONFIG_FILE" ] || CONFIG_DIR="$(dirname "$CONFIG_FILE")"
  if [ -z "$CONFIG_FILE" ] && [ -f "${CONFIG_DIR}/config.yaml" ]; then
    CONFIG_FILE="${CONFIG_DIR}/config.yaml"
  fi

  DATA_DIR="${OPENMILI_DATA_DIR:-}"
  if [ -z "$DATA_DIR" ] && [ -n "$CONFIG_FILE" ] && [ -f "$CONFIG_FILE" ]; then
    DATA_DIR="$(sed -n 's/^[[:space:]]*data_dir:[[:space:]]*"\{0,1\}\([^"]*\)"\{0,1\}[[:space:]]*$/\1/p' "$CONFIG_FILE" | head -n 1)"
  fi
  if [ -z "$DATA_DIR" ]; then
    if [ -f "/var/lib/openmili-vpn/data/openmili.db" ]; then DATA_DIR="/var/lib/openmili-vpn/data"
    elif [ -f "/var/lib/openmili-vpn/openmili.db" ]; then DATA_DIR="/var/lib/openmili-vpn"
    elif [ -d "/var/lib/openmili-vpn/data" ]; then DATA_DIR="/var/lib/openmili-vpn/data"
    else DATA_DIR="/var/lib/openmili-vpn"; fi
  fi

  SINGBOX_BIN="${OPENMILI_SINGBOX_BIN:-}"
  if [ -z "$SINGBOX_BIN" ] && [ -n "$CONFIG_FILE" ] && [ -r "$CONFIG_FILE" ]; then
    SINGBOX_BIN="$(sed -n 's/^[[:space:]]*singbox_bin:[[:space:]]*"\{0,1\}\([^"#]*\)"\{0,1\}[[:space:]]*$/\1/p' "$CONFIG_FILE" | head -n 1)"
  fi
  if [ -z "$SINGBOX_BIN" ]; then
    if [ -x "/usr/local/bin/sing-box" ]; then SINGBOX_BIN="/usr/local/bin/sing-box"
    else SINGBOX_BIN="$(command -v sing-box 2>/dev/null || true)"; fi
  fi

  if [ -d "$CONFIG_DIR" ] && [ -w "$CONFIG_DIR" ]; then LANG_FILE="${CONFIG_DIR}/cli.lang"
  else LANG_FILE="${DATA_DIR}/cli.lang"; fi
}

detect_init() {
  if [ "${MILI_CONTAINER:-}" = 1 ]; then echo "docker"
  elif [ -f "$CONFIG_DIR/mili-install.json" ] && grep -Eq '"service"[[:space:]]*:[[:space:]]*"standalone"' "$CONFIG_DIR/mili-install.json"; then echo "standalone"
  elif [ -f "/.dockerenv" ] || [ -n "${container:-}" ]; then echo "docker"
  elif command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then echo "systemd"
  elif command -v rc-service >/dev/null 2>&1 && [ -f "/etc/init.d/${SERVICE_NAME}" ]; then echo "openrc"
  else echo "standalone"; fi
}

normalize_lang() {
  case "$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')" in
    zh-tw|zh_tw|zh-hk|zh_hk|hant|tw|2) echo "zh-TW" ;;
    zh*|cn|1) echo "zh-CN" ;;
    en*|3) echo "en-US" ;;
    ja*|jp|4) echo "ja-JP" ;;
    ko*|kr|5) echo "ko-KR" ;;
    ru*|6) echo "ru-RU" ;;
    es*|7) echo "es-ES" ;;
    *) echo "" ;;
  esac
}

init_lang() {
  UI_LANG=""
  if [ -n "${OPENMILI_LANG:-}" ]; then UI_LANG="$(normalize_lang "$OPENMILI_LANG")"; fi
  if [ -z "$UI_LANG" ] && [ -f "$LANG_FILE" ]; then UI_LANG="$(normalize_lang "$(cat "$LANG_FILE" 2>/dev/null || true)")"; fi
  if [ -z "$UI_LANG" ]; then
    SYS_LOCALE="${LC_ALL:-${LANG:-en_US}}"
    UI_LANG="$(normalize_lang "$SYS_LOCALE")"
  fi
  [ -z "$UI_LANG" ] && UI_LANG="en-US"
  load_i18n "$UI_LANG"
}

save_lang() {
  UI_LANG="$1"
  mkdir -p "$(dirname "$LANG_FILE")" 2>/dev/null || true
  printf '%s\n' "$UI_LANG" > "$LANG_FILE" 2>/dev/null || true
  load_i18n "$UI_LANG"
}

load_i18n() {
  case "$1" in
    zh-CN)
      T_TITLE="米粒 sing-box 面板"
      T_PANEL="面板状态"; T_CORE="内核状态"; T_NODES="节点数量"; T_SUBS="订阅"; T_RUN="运行中"; T_STOP="已停止"; T_MISS="未安装"
      T_SEC_SVC="服务管理"; T_SEC_SEC="面板与安全"; T_SEC_SYS="系统与运维"
      T_M1="启动面板"; T_M2="停止面板"; T_M3="重启面板"; T_M4="查看状态与日志"; T_M5="校验并重载 sing-box 内核"
      T_M6="面板地址与账号"; T_M7="重置管理员随机密码"; T_M8="修改账号密码"; T_M9="修改监听端口 / 面板路径"; T_M10="应急解锁 (关闭 2FA / 清空 IP 白名单)"
      T_M11="备份 / 恢复面板数据 (JSON)"; T_M12="开启 TCP BBR 加速"; T_M13="防火墙端口管理"; T_M14="更新面板 / sing-box"; T_M15="卸载 Mili-UI"; T_M16="切换语言 / Language"; T_M0="退出菜单"
      T_PROMPT="请输入选项"; T_PAUSE="按回车键返回菜单..."; T_INVALID="无效选项，请重新输入"
      T_NEED_ROOT="需要 root 权限执行此操作 (请使用 sudo mili)"
      T_OK="操作成功"; T_FAIL="操作失败"; T_CANCEL="已取消"
      T_CONTAINER_HINT="请在宿主机运行 mili-docker 管理容器"
      T_PORT_IN="新监听端口 (1-65535，回车跳过)"; T_PATH_IN="新面板路径 (如 /openmili，回车跳过)"
      T_UNLOCK_Q="1) 关闭 2FA  2) 清空 IP 白名单  3) 全部重置  0) 返回"
      T_BK_Q="1) 导出 JSON 备份  2) 从 JSON 恢复  0) 返回"; T_BK_FILE="备份文件路径"
      T_FW_Q="1) 放行端口  2) 移除端口  3) 查看规则  0) 返回"; T_FW_PORT="端口号 (例如 443 或 13758/udp)"
      T_MIRROR_IN="GitHub 加速镜像前缀 (留空直连，如 https://ghfast.top/)"
      T_LANG_TITLE="选择终端语言"; T_BYE="已退出 米粒 sing-box 面板 · 终端管理"
      ;;
    zh-TW)
      T_TITLE="米粒 sing-box 面板 · 終端管理"
      T_PANEL="面板狀態"; T_CORE="核心狀態"; T_NODES="節點數量"; T_SUBS="訂閱"; T_RUN="執行中"; T_STOP="已停止"; T_MISS="未安裝"
      T_SEC_SVC="服務管理"; T_SEC_SEC="面板與安全"; T_SEC_SYS="系統與維運"
      T_M1="啟動面板"; T_M2="停止面板"; T_M3="重啟面板"; T_M4="檢視狀態與日誌"; T_M5="驗證並重載 sing-box 核心"
      T_M6="檢視面板存取資訊"; T_M7="重設管理員隨機密碼"; T_M8="自訂管理員帳號/密碼"; T_M9="修改監聽連接埠 / 面板路徑"; T_M10="應急解鎖 (關閉 2FA / 清空 IP 白名單)"
      T_M11="備份 / 還原面板資料 (JSON)"; T_M12="啟用 TCP BBR 加速"; T_M13="防火牆連接埠管理"; T_M14="更新面板 / 選擇 sing-box 版本"; T_M15="移除 Mili-UI"; T_M16="切換語言 / Language"; T_M0="離開選單"
      T_PROMPT="請輸入選項"; T_PAUSE="按 Enter 返回選單..."; T_INVALID="無效選項，請重新輸入"
      T_NEED_ROOT="需要 root 權限執行此操作 (請使用 sudo mili)"
      T_OK="操作成功"; T_FAIL="操作失敗"; T_CANCEL="已取消"
      T_CONTAINER_HINT="目前為容器環境，請在主機執行 mili-docker"
      T_PORT_IN="新監聽連接埠 (1-65535，Enter 略過)"; T_PATH_IN="新面板路徑 (如 /openmili，Enter 略過)"
      T_UNLOCK_Q="1) 關閉 2FA  2) 清空 IP 白名單  3) 全部重設  0) 返回"
      T_BK_Q="1) 匯出 JSON 備份  2) 從 JSON 還原  0) 返回"; T_BK_FILE="備份檔案路徑"
      T_FW_Q="1) 放行連接埠  2) 移除連接埠  3) 檢視規則  0) 返回"; T_FW_PORT="連接埠號 (如 443 或 13758/udp)"
      T_MIRROR_IN="GitHub 代理前綴 (留空直連，如 https://ghfast.top/)"
      T_LANG_TITLE="選擇終端語言"; T_BYE="已離開 米粒 sing-box 面板 · 終端管理"
      ;;
    ja-JP)
      T_TITLE="Mili-UI ターミナル管理センター"
      T_PANEL="パネル"; T_CORE="コア"; T_NODES="ノード"; T_SUBS="購読"; T_RUN="稼働中"; T_STOP="停止中"; T_MISS="未導入"
      T_SEC_SVC="サービス管理"; T_SEC_SEC="パネルとセキュリティ"; T_SEC_SYS="システム保守"
      T_M1="パネルを起動"; T_M2="パネルを停止"; T_M3="パネルを再起動"; T_M4="ステータスとログ表示"; T_M5="sing-box 設定検証・再読込"
      T_M6="パネル接続情報を表示"; T_M7="管理者パスワードをランダム初期化"; T_M8="管理者ユーザー/パスワード設定"; T_M9="待受ポート / パネルパス変更"; T_M10="緊急解除 (2FA無効化 / IP許可リスト初期化)"
      T_M11="データ バックアップ / 復元 (JSON)"; T_M12="TCP BBR 最適化を有効化"; T_M13="ファイアウォール ポート管理"; T_M14="パネル更新 / sing-box バージョン選択"; T_M15="Mili-UI をアンインストール"; T_M16="言語切替 / Language"; T_M0="終了"
      T_PROMPT="番号を入力"; T_PAUSE="Enter キーでメニューへ戻る..."; T_INVALID="無効な選択です"
      T_NEED_ROOT="root 権限が必要です (sudo mili を使用)"
      T_OK="完了しました"; T_FAIL="失敗しました"; T_CANCEL="キャンセルしました"
      T_CONTAINER_HINT="コンテナ環境のためホスト側で mili-docker を実行してください"
      T_PORT_IN="新ポート (1-65535、空でスキップ)"; T_PATH_IN="新パス (例 /openmili、空でスキップ)"
      T_UNLOCK_Q="1) 2FA無効化  2) IP許可リスト消去  3) 両方実行  0) 戻る"
      T_BK_Q="1) JSON バックアップ出力  2) JSON から復元  0) 戻る"; T_BK_FILE="ファイルパス"
      T_FW_Q="1) ポート許可  2) ポート削除  3) ルール表示  0) 戻る"; T_FW_PORT="ポート (例 443 または 13758/udp)"
      T_MIRROR_IN="GitHub ミラー接頭辞 (空で直接接続)"
      T_LANG_TITLE="表示言語を選択"; T_BYE="終了しました"
      ;;
    ko-KR)
      T_TITLE="Mili-UI 터미널 제어 센터"
      T_PANEL="패널"; T_CORE="코어"; T_NODES="노드"; T_SUBS="구독"; T_RUN="실행 중"; T_STOP="중지됨"; T_MISS="미설치"
      T_SEC_SVC="서비스 관리"; T_SEC_SEC="패널 및 보안"; T_SEC_SYS="시스템 유지보수"
      T_M1="패널 시작"; T_M2="패널 중지"; T_M3="패널 재시작"; T_M4="상태 및 실시간 로그"; T_M5="sing-box 설정 검증 및 리로드"
      T_M6="패널 접속 정보 보기"; T_M7="관리자 비밀번호 무작위 초기화"; T_M8="관리자 계정/비밀번호 설정"; T_M9="리스닝 포트 / 웹 경로 변경"; T_M10="긴급 잠금 해제 (2FA 끄기 / IP 화이트리스트 초기화)"
      T_M11="데이터 백업 / 복원 (JSON)"; T_M12="TCP BBR 가속 활성화"; T_M13="방화벽 포트 관리"; T_M14="패널 업데이트 / sing-box 버전 선택"; T_M15="Mili-UI 제거"; T_M16="언어 변경 / Language"; T_M0="종료"
      T_PROMPT="번호 선택"; T_PAUSE="Enter 키를 눌러 메뉴로 돌아가기..."; T_INVALID="잘못된 선택입니다"
      T_NEED_ROOT="root 권한이 필요합니다 (sudo mili 사용)"
      T_OK="성공했습니다"; T_FAIL="실패했습니다"; T_CANCEL="취소되었습니다"
      T_CONTAINER_HINT="컨테이너 환경입니다. 호스트에서 mili-docker 을 실행하세요"
      T_PORT_IN="새 포트 (1-65535, Enter 건너뛰기)"; T_PATH_IN="새 경로 (예 /openmili, Enter 건너뛰기)"
      T_UNLOCK_Q="1) 2FA 비활성화  2) IP 화이트리스트 삭제  3) 모두 초기화  0) 뒤로"
      T_BK_Q="1) JSON 백업 내보내기  2) JSON 복원  0) 뒤로"; T_BK_FILE="백업 파일 경로"
      T_FW_Q="1) 포트 허용  2) 포트 차단  3) 규칙 보기  0) 뒤로"; T_FW_PORT="포트 번호 (예 443 또는 13758/udp)"
      T_MIRROR_IN="GitHub 미러 접두사 (비워두면 직접 연결)"
      T_LANG_TITLE="터미널 언어 선택"; T_BYE="종료되었습니다"
      ;;
    ru-RU)
      T_TITLE="Mili-UI Консоль управления"
      T_PANEL="Панель"; T_CORE="Ядро"; T_NODES="Узлы"; T_SUBS="Подписки"; T_RUN="Работает"; T_STOP="Остановлен"; T_MISS="Нет"
      T_SEC_SVC="Управление службой"; T_SEC_SEC="Панель и безопасность"; T_SEC_SYS="Система и обслуживание"
      T_M1="Запустить панель"; T_M2="Остановить панель"; T_M3="Перезапустить панель"; T_M4="Статус и журнал логов"; T_M5="Проверить и перезагрузить sing-box"
      T_M6="Показать данные доступа"; T_M7="Сбросить пароль администратора"; T_M8="Задать логин и пароль"; T_M9="Изменить порт / Web Path"; T_M10="Сброс защиты (откл. 2FA / очистить IP-фильтр)"
      T_M11="Резервная копия / Восстановление (JSON)"; T_M12="Включить TCP BBR"; T_M13="Управление портами брандмауэра"; T_M14="Обновить панель / выбрать версию sing-box"; T_M15="Удалить Mili-UI"; T_M16="Сменить язык / Language"; T_M0="Выход"
      T_PROMPT="Выберите пункт"; T_PAUSE="Нажмите Enter для возврата..."; T_INVALID="Неверный выбор"
      T_NEED_ROOT="Требуются права root (используйте sudo mili)"
      T_OK="Успешно выполнено"; T_FAIL="Ошибка выполнения"; T_CANCEL="Отменено"
      T_CONTAINER_HINT="Запущено в контейнере: используйте mili-docker на хосте"
      T_PORT_IN="Новый порт (1-65535, Enter пропустить)"; T_PATH_IN="Новый путь (напр. /openmili, Enter пропустить)"
      T_UNLOCK_Q="1) Отключить 2FA  2) Очистить IP-список  3) Сбросить всё  0) Назад"
      T_BK_Q="1) Экспорт JSON  2) Восстановить из JSON  0) Назад"; T_BK_FILE="Путь к файлу"
      T_FW_Q="1) Открыть порт  2) Закрыть порт  3) Показать правила  0) Назад"; T_FW_PORT="Порт (напр. 443 или 13758/udp)"
      T_MIRROR_IN="Зеркало GitHub (оставьте пустым для прямого доступа)"
      T_LANG_TITLE="Выберите язык интерфейса"; T_BYE="Выход из Mili-UI CLI"
      ;;
    es-ES)
      T_TITLE="Mili-UI Centro de Control"
      T_PANEL="Panel"; T_CORE="Núcleo"; T_NODES="Nodos"; T_SUBS="Suscrip."; T_RUN="Activo"; T_STOP="Detenido"; T_MISS="No inst."
      T_SEC_SVC="Gestión del servicio"; T_SEC_SEC="Panel y seguridad"; T_SEC_SYS="Sistema y mantenimiento"
      T_M1="Iniciar panel"; T_M2="Detener panel"; T_M3="Reiniciar panel"; T_M4="Estado y registros"; T_M5="Validar y recargar sing-box"
      T_M6="Mostrar acceso y URLs"; T_M7="Restablecer contraseña aleatoria"; T_M8="Definir usuario y contraseña"; T_M9="Cambiar puerto / ruta web"; T_M10="Desbloqueo de emergencia (2FA / lista IP)"
      T_M11="Copia de seguridad / Restaurar (JSON)"; T_M12="Activar aceleración TCP BBR"; T_M13="Gestión de puertos del firewall"; T_M14="Actualizar panel / elegir versión de sing-box"; T_M15="Desinstalar Mili-UI"; T_M16="Cambiar idioma / Language"; T_M0="Salir"
      T_PROMPT="Elige una opción"; T_PAUSE="Pulsa Enter para volver..."; T_INVALID="Opción no válida"
      T_NEED_ROOT="Se requieren permisos de root (usa sudo mili)"
      T_OK="Operación completada"; T_FAIL="Operación fallida"; T_CANCEL="Cancelado"
      T_CONTAINER_HINT="Entorno contenedor: usa mili-docker en el host"
      T_PORT_IN="Nuevo puerto (1-65535, Enter omitir)"; T_PATH_IN="Nueva ruta (ej. /openmili, Enter omitir)"
      T_UNLOCK_Q="1) Desactivar 2FA  2) Limpiar lista IP  3) Todo  0) Volver"
      T_BK_Q="1) Exportar JSON  2) Restaurar JSON  0) Volver"; T_BK_FILE="Ruta del archivo"
      T_FW_Q="1) Abrir puerto  2) Cerrar puerto  3) Ver reglas  0) Volver"; T_FW_PORT="Puerto (ej. 443 o 13758/udp)"
      T_MIRROR_IN="Prefijo mirror GitHub (vacío para directo)"
      T_LANG_TITLE="Seleccionar idioma"; T_BYE="Saliendo de Mili-UI CLI"
      ;;
    *)
      T_TITLE="Mili-UI Terminal Control Center"
      T_PANEL="Panel"; T_CORE="Core"; T_NODES="Nodes"; T_SUBS="Subs"; T_RUN="Running"; T_STOP="Stopped"; T_MISS="Missing"
      T_SEC_SVC="Service Control"; T_SEC_SEC="Panel & Security"; T_SEC_SYS="System & Maintenance"
      T_M1="Start Panel"; T_M2="Stop Panel"; T_M3="Restart Panel"; T_M4="Service Status & Logs"; T_M5="Validate & Reload sing-box Core"
      T_M6="Show Panel Access Info & URLs"; T_M7="Reset Admin Password (Random)"; T_M8="Set Custom Username / Password"; T_M9="Change Listen Port / Web Path"; T_M10="Emergency Unlock (Disable 2FA / Clear IP Whitelist)"
      T_M11="Backup / Restore Panel Data (JSON)"; T_M12="Enable TCP BBR Optimization"; T_M13="Firewall Port Management"; T_M14="Update panel / choose sing-box version"; T_M15="Uninstall Mili-UI"; T_M16="Switch Language"; T_M0="Exit"
      T_PROMPT="Select an option"; T_PAUSE="Press Enter to return..."; T_INVALID="Invalid selection"
      T_NEED_ROOT="Root privileges required (run with sudo mili)"
      T_OK="Success"; T_FAIL="Failed"; T_CANCEL="Cancelled"
      T_CONTAINER_HINT="Running inside a container; manage main process via mili-docker"
      T_PORT_IN="New listen port (1-65535, Enter to skip)"; T_PATH_IN="New web path (e.g. /openmili, Enter to skip)"
      T_UNLOCK_Q="1) Disable 2FA  2) Clear IP Whitelist  3) Reset Both  0) Back"
      T_BK_Q="1) Export JSON Backup  2) Restore from JSON  0) Back"; T_BK_FILE="Backup file path"
      T_FW_Q="1) Allow Port  2) Remove Port  3) List Rules  0) Back"; T_FW_PORT="Port (e.g. 443 or 13758/udp)"
      T_MIRROR_IN="GitHub mirror prefix (blank for direct)"
      T_LANG_TITLE="Select Terminal Language"; T_BYE="Exited Mili-UI Control Center"
      ;;
  esac
}

msg_ok() { printf "%b[OK]%b %s\n" "$C_GREEN" "$C_RESET" "$1"; }
msg_warn() { printf "%b[!]%b %s\n" "$C_YELLOW" "$C_RESET" "$1"; }
msg_err() { printf "%b[ERR]%b %s\n" "$C_RED" "$C_RESET" "$1" >&2; }

require_root() {
  if [ "$(id -u)" -ne 0 ]; then
    msg_err "$T_NEED_ROOT"
    return 1
  fi
}

panel_cli() {
  if [ -z "$PANEL_BIN" ] || [ ! -x "$PANEL_BIN" ]; then
    msg_err "openmili-panel binary not found"
    return 1
  fi
  if [ -n "$CONFIG_FILE" ] && [ -f "$CONFIG_FILE" ]; then
    "$PANEL_BIN" --config "$CONFIG_FILE" "$@"
  else
    "$PANEL_BIN" --data-dir "$DATA_DIR" --singbox-bin "${SINGBOX_BIN:-sing-box}" "$@"
  fi
}

panel_pid() {
  candidate="$(cat "$DATA_DIR/openmili-panel.pid" 2>/dev/null)" || return 1
  case "$candidate" in ''|*[!0-9]*) return 1 ;; esac
  [ "$candidate" -gt 1 ] || { [ "$candidate" = 1 ] && [ "${MILI_CONTAINER:-}" = 1 ]; } || return 1
  running_bin="$(readlink "/proc/$candidate/exe" 2>/dev/null)" || return 1
  actual_bin="$(readlink -f "$PANEL_BIN" 2>/dev/null)" || return 1
  [ "${running_bin% (deleted)}" = "$actual_bin" ] || return 1
  printf '%s' "$candidate"
}

is_panel_running() { panel_pid >/dev/null; }

wait_for_panel() {
  read_panel_meta
  for attempt in $(seq 1 20); do
    if panel_health | grep -Fq '"status":"ok"'; then
      return 0
    fi
    sleep 1
  done
  msg_err "$(mili_text '面板尚未响应，请运行 mili status 查看日志' 'The panel did not respond. Run mili status for logs')"
  return 1
}

# Query this instance. A machine-wide process search can match another
# instance and fails on minimal systems without ps or pgrep.
panel_health() {
  local endpoint="http://127.0.0.1:$META_PORT/api/v1/health"
  if command -v curl >/dev/null 2>&1; then
    curl -q -fsS --noproxy '*' --max-time 2 "$endpoint" 2>/dev/null
  elif command -v wget >/dev/null 2>&1; then
    wget -Y off -q -T 2 -O - "$endpoint" 2>/dev/null
  else
    return 1
  fi
}

detect_ips() {
  IP_V4="$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.*src \([0-9.]*\).*/\1/p' | head -n 1)"
  [ -z "$IP_V4" ] && IP_V4="$(hostname -i 2>/dev/null | awk '{print $1}')"
  [ -z "$IP_V4" ] && IP_V4="127.0.0.1"
  IP_V6="$(ip -6 addr show scope global 2>/dev/null | sed -n 's/.*inet6 \([0-9a-fA-F:]*\)\/.*/\1/p' | head -n 1)"
}

read_panel_meta() {
  META_HOST="" META_LOCAL=false META_EDITION=full META_VER="unknown" META_PORT="8080" META_PATH="/openmili" META_USER="" META_TLS_PORT="" META_TLS_DOMAIN="" META_2FA="false" META_WL="" META_NODES="0/0" META_SUBS="0"
  if [ -n "$PANEL_BIN" ] && [ -x "$PANEL_BIN" ]; then
    OUT="$(panel_cli --show-info 2>/dev/null || true)"
    if [ -n "$OUT" ]; then
      META_HOST=$(printf '%s\n' "$OUT" | sed -n 's/^PANEL_HOST=//p' | head -n 1)
      META_LOCAL=$(printf '%s\n' "$OUT" | sed -n 's/^LOCAL_ADDRESS=//p' | head -n 1)
      META_EDITION="$(printf '%s\n' "$OUT" | sed -n 's/^EDITION=//p' | head -n 1)"
      META_VER="$(printf '%s\n' "$OUT" | sed -n 's/^VERSION=//p' | head -n 1)"
      META_PORT="$(printf '%s\n' "$OUT" | sed -n 's/^LISTEN_PORT=//p' | head -n 1)"
      META_PATH="$(printf '%s\n' "$OUT" | sed -n 's/^WEB_PATH=//p' | head -n 1)"
      META_USER="$(printf '%s\n' "$OUT" | sed -n 's/^USERNAME=//p' | head -n 1)"
      META_TLS_PORT="$(printf '%s\n' "$OUT" | sed -n 's/^TLS_PORT=//p' | head -n 1)"
      META_TLS_DOMAIN="$(printf '%s\n' "$OUT" | sed -n 's/^TLS_DOMAIN=//p' | head -n 1)"
      META_2FA="$(printf '%s\n' "$OUT" | sed -n 's/^TWO_FACTOR=//p' | head -n 1)"
      META_WL="$(printf '%s\n' "$OUT" | sed -n 's/^IP_WHITELIST=//p' | head -n 1)"
      NE="$(printf '%s\n' "$OUT" | sed -n 's/^NODES_ENABLED=//p' | head -n 1)"
      NT="$(printf '%s\n' "$OUT" | sed -n 's/^NODES_TOTAL=//p' | head -n 1)"
      META_NODES="${NE:-0}/${NT:-0}"
      if [ "$META_NODES" = 0/0 ]; then META_NODES=0; fi
      META_SUBS="$(printf '%s\n' "$OUT" | sed -n 's/^SUBS_TOTAL=//p' | head -n 1)"
    fi
  fi
  if [ -n "$CONFIG_FILE" ] && [ -f "$CONFIG_FILE" ]; then
    CFG_LISTEN="$(sed -n 's/^[[:space:]]*listen:[[:space:]]*"\{0,1\}[^:]*:\([0-9]*\)"\{0,1\}[[:space:]]*$/\1/p' "$CONFIG_FILE" | head -n 1)"
    [ -n "$CFG_LISTEN" ] && META_PORT="$CFG_LISTEN"
  fi
  SB_VER=""
  if [ -n "$SINGBOX_BIN" ] && [ -x "$SINGBOX_BIN" ]; then
    SB_VER="$("$SINGBOX_BIN" version 2>/dev/null | head -n 1 | awk '{print $3}')"
  fi
}

svc_start() {
  require_root || return 1
  case "$(detect_init)" in
    systemd) systemctl start "$SERVICE_NAME" && wait_for_panel && msg_ok "$T_M1" || { msg_err "$T_FAIL"; return 1; } ;;
    openrc) rc-service "$SERVICE_NAME" start && wait_for_panel && msg_ok "$T_M1" || { msg_err "$T_FAIL"; return 1; } ;;
    docker) msg_warn "$T_CONTAINER_HINT" ;;
    *)
      if is_panel_running; then msg_ok "$T_RUN"; return 0; fi
      if [ -n "$CONFIG_FILE" ] && [ -f "$CONFIG_FILE" ]; then
        nohup "$PANEL_BIN" --config "$CONFIG_FILE" >"$DATA_DIR/openmili-panel.log" 2>&1 &
      else
        nohup "$PANEL_BIN" --data-dir "$DATA_DIR" >"$DATA_DIR/openmili-panel.log" 2>&1 &
      fi
      sleep 1
      wait_for_panel && msg_ok "$T_M1"
      ;;
  esac
}

svc_stop() {
  require_root || return 1
  case "$(detect_init)" in
    systemd) systemctl stop "$SERVICE_NAME" && msg_ok "$T_M2" || { msg_err "$T_FAIL"; return 1; } ;;
    openrc) rc-service "$SERVICE_NAME" stop && msg_ok "$T_M2" || { msg_err "$T_FAIL"; return 1; } ;;
    docker) msg_warn "$T_CONTAINER_HINT" ;;
    *)
      running_pid="$(panel_pid)" || { msg_warn "$T_STOP"; return 0; }
      kill -TERM "$running_pid" || return 1
      for attempt in $(seq 1 15); do
        running_bin="$(readlink "/proc/$running_pid/exe" 2>/dev/null || true)"
        if [ "${running_bin% (deleted)}" != "$(readlink -f "$PANEL_BIN")" ]; then
          msg_ok "$T_M2"
          return 0
        fi
        sleep 1
      done
      msg_err "$T_FAIL"
      return 1
      ;;
  esac
}

svc_restart() {
  require_root || return 1
  case "$(detect_init)" in
    systemd) systemctl restart "$SERVICE_NAME" && wait_for_panel && msg_ok "$T_M3" || { msg_err "$T_FAIL"; return 1; } ;;
    openrc) rc-service "$SERVICE_NAME" restart && wait_for_panel && msg_ok "$T_M3" || { msg_err "$T_FAIL"; return 1; } ;;
    docker) msg_warn "$T_CONTAINER_HINT" ;;
    *) svc_stop && svc_start ;;
  esac
}

svc_status_logs() {
  case "$(detect_init)" in
    systemd)
      systemctl status "$SERVICE_NAME" --no-pager -l || true
      printf "\n%b--- Journal (last 30 lines) ---%b\n" "$C_CYAN" "$C_RESET"
      journalctl -u "$SERVICE_NAME" -n 30 --no-pager || true
      ;;
    openrc)
      rc-service "$SERVICE_NAME" status || true
      [ -f /var/log/openmili-panel.log ] && tail -n 30 /var/log/openmili-panel.log
      ;;
    *)
      ps aux 2>/dev/null | grep -E "openmili-panel|sing-box" | grep -v grep || ps 2>/dev/null | grep -E "openmili-panel|sing-box" | grep -v grep || true
      printf "\n%b--- Listening Ports ---%b\n" "$C_CYAN" "$C_RESET"
      (ss -tuln 2>/dev/null || netstat -tuln 2>/dev/null || true) | head -n 25
      [ ! -f "$DATA_DIR/openmili-panel.log" ] || tail -n 20 "$DATA_DIR/openmili-panel.log"
      ;;
  esac
}

action_reload_core() {
  P_PID="$(panel_pid || true)"
  if [ -n "$P_PID" ]; then
    if panel_cli --check-core && kill -HUP "$P_PID" 2>/dev/null; then
      msg_ok "$T_M5 (SIGHUP -> PID $P_PID)"
    else
      msg_err "$T_FAIL"
      return 1
    fi
  elif panel_cli --check-core; then
    if [ "$(detect_init)" = "systemd" ] || [ "$(detect_init)" = "openrc" ]; then
      svc_restart
    else
      msg_ok "$T_M5"
    fi
  else
    msg_err "$T_FAIL"
    return 1
  fi
}

menu_line() {
  printf '  %b────────────────────────────────────%b\n' "$C_DIM" "$C_RESET"
}

menu_header() {
  printf '\n  %b◢◤%b  %bMili-UI%b  %s · %s\n' "$C_ACCENT" "$C_RESET" "$C_BOLD" "$C_RESET" "$META_VER" "$META_EDITION"
}

menu_section() {
  printf '\n  %b── %s%b\n' "$C_CYAN$C_BOLD" "$1" "$C_RESET"
}

menu_item() {
  printf '  %b[%s]%b  %s\n' "$C_CYAN" "$1" "$C_RESET" "$2"
}

# Local health checks cannot determine reachability through a cloud firewall.
# Never insert rules ahead of a managed 1Panel chain during automatic setup.
uses_1panel_firewall() {
  [ "${MILI_1PANEL:-}" = 1 ] || { command -v iptables >/dev/null 2>&1 &&
    iptables -S INPUT 2>/dev/null | grep -Eq ' -j 1PANEL_BASIC(_BEFORE|_AFTER)?$'; }
}

access_hint() {
  if uses_1panel_firewall; then
    printf '  %b%s%b\n' "$C_YELLOW" "$(mili_text '检测到 1Panel，请检查「安全 → 防火墙」' 'Check 1Panel → Security → Firewall and your cloud firewall')" "$C_RESET"
  fi
  printf '  %s  %s/TCP\n' "$(mili_text '防火墙与安全组仅向自己的 IP 放行' 'Restrict panel access to your IP in both firewalls on')" "$1"
}

# Values are printed with %s, so user input never becomes a format string.
print_login() {
  menu_section "$(mili_text '登录信息' 'Sign in')"
  print_panel_urls
  printf '  %s  %b%s%b\n' "$(mili_text '管理员账号' 'Username')" "$C_BOLD" "$META_USER" "$C_RESET"
  if [ -n "$1" ]; then
    printf '  %s  %b%s%b\n' "$(mili_text '管理员密码' 'Password')" "$C_BOLD" "$1" "$C_RESET"
    printf '  %b%s%b\n' "$C_YELLOW" "$(mili_text '请保存以上信息，密码仅显示一次。' 'Save these details now. The password is shown only once.')" "$C_RESET"
  fi
}

# Only the installer passes a one-time password on stdin. Later calls to
# `mili info` can reprint the URL and username without keeping a plaintext copy.
show_access() {
  read_panel_meta
  command_name=${1:-mili}
  if [ "${MILI_CONTAINER:-}" = 1 ] && [ "$#" = 0 ]; then command_name=mili-docker;fi
  password=''
  if [ "$#" -gt 0 ]; then
    while IFS= read -r entry; do
      case "$entry" in
        PASSWORD=*) password=${entry#PASSWORD=} ;;
        USERNAME=*) META_USER=${entry#USERNAME=} ;;
        LISTEN_PORT=*) META_PORT=${entry#LISTEN_PORT=} ;;
        WEB_PATH=*) META_PATH=${entry#WEB_PATH=} ;;
      esac
    done
    if [ "${2:-}" = http ]; then META_TLS_DOMAIN=''; fi
  fi
  menu_header
  menu_line
  print_login "$password"
  if [ -z "$password" ] && [ "$#" -gt 0 ]; then
    printf '  %s\n' "$(mili_text '沿用原账号和密码。' 'Your existing login details are unchanged.')"
  fi
  password='' entry=''
  menu_section "$(mili_text '访问与端口' 'Network')"
  access_port=$META_PORT
  if [ -n "$META_TLS_DOMAIN" ] && [ "${META_TLS_PORT:-0}" -gt 0 ]; then
    access_port=$META_TLS_PORT
    printf '  %s  %s     %s  %s\n' "$(mili_text 'HTTPS 端口' 'HTTPS port')" "$access_port" "$(mili_text '网址后缀' 'Login path')" "$META_PATH"
  else
    printf '  %s  %s     %s  %s\n' "$(mili_text '面板端口' 'HTTP port')" "$access_port" "$(mili_text '网址后缀' 'Login path')" "$META_PATH"
    if [ "$META_LOCAL" = true ]; then
      printf '  %b%s  %s host%b\n' "$C_YELLOW" "$(mili_text '仅检测到本地地址，设置公网 IP 请运行' 'Local address only. To set a public IP run')" "$command_name" "$C_RESET"
    fi
    printf '  %s  %s https\n' "$(mili_text '公网登录前请启用 HTTPS' 'Enable HTTPS before remote sign-in')" "$command_name"
  fi
  access_hint "$access_port"
  menu_section "$(mili_text '常用命令' 'Commands')"
  printf '  %s      %b%s%b\n  %s      %s info\n  %s  %s passwd\n' \
    "$(mili_text '管理菜单' 'Menu')" "$C_CYAN$C_BOLD" "$command_name" "$C_RESET" "$(mili_text '登录信息' 'Login details')" "$command_name" "$(mili_text '修改账号密码' 'Credentials')" "$command_name"
  if [ "$#" -gt 0 ] && [ "$META_NODES" = 0 ] && [ "$META_SUBS" = 0 ]; then
    menu_line
    printf '  %b→%b  %s\n' "$C_ACCENT" "$C_RESET" "$(mili_text '登录后点击「创建首个节点」，订阅可按需添加。' 'Sign in and create your first node. Subscriptions are optional.')"
  fi
  printf '\n'
}

action_show_info() {
  show_access
  printf '  %s  %s     %s  %s     sing-box  %s\n' "$T_NODES" "$META_NODES" "$T_SUBS" "$META_SUBS" "${SB_VER:-$T_MISS}"
  if [ "$META_2FA" = true ]; then printf '  2FA (TOTP)  ✓\n'; fi
  if [ -n "$META_WL" ]; then printf '  %s  %s\n' "$(mili_text 'IP 白名单' 'IP whitelist')" "$META_WL"; fi
}

# The CLI returns machine-readable fields. Keep credentials off command lines
# and show the same login details as the installer after a password change.
show_changed_login() {
  local updated_password
  updated_password=$(printf '%s\n' "$1" | sed -n 's/^PASSWORD=//p')
  [ -n "$updated_password" ] || { msg_err "$T_FAIL";return 1; }
  read_panel_meta
  print_login "$updated_password"
}

action_reset_admin() {
  local result
  result=$(panel_cli --reset-admin) || return 1
  show_changed_login "$result"
}

mili_text() {
  case "$UI_LANG" in zh-*) printf '%s' "$1" ;; *) printf '%s' "$2" ;; esac
}

read_secret() {
  saved_tty=""
  if [ -t 0 ] && command -v stty >/dev/null 2>&1; then
    saved_tty="$(stty -g)" || return 1
    trap 'stty "$saved_tty"; exit 130' HUP INT TERM
    stty -echo || return 1
  fi
  printf '%s: ' "$1" >&2
  read_ok=0
  IFS= read -r SECRET_VAL || read_ok=1
  if [ -n "$saved_tty" ]; then
    stty "$saved_tty"
    trap - HUP INT TERM
    printf '\n' >&2
  fi
  return "$read_ok"
}

choose_admin() {
  require_root || return 1
  default_user="${1:-}"
  if [ -z "$default_user" ];then msg_err "$(mili_text '读取管理员账号失败，请检查面板配置' 'Cannot read administrator username. Check the panel configuration.')";return 1;fi
  printf '%s [%s]: ' "$(mili_text '管理员用户名' 'Administrator username')" "$default_user" >&2
  IFS= read -r NEW_USER || return 1
  NEW_USER="${NEW_USER:-$default_user}"
  while :; do
    read_secret "$(mili_text '管理员密码（8–72 字节，直接回车生成随机密码）' 'Administrator password (8–72 bytes; Enter generates one)')" || return 1
    new_password="$SECRET_VAL"
    if [ -z "$new_password" ]; then
      break
    fi
    byte_count="$(printf '%s' "$new_password" | wc -c)"
    if [ "$byte_count" -lt 8 ] || [ "$byte_count" -gt 72 ]; then
      msg_err "$(mili_text '密码长度须为 8–72 字节' 'Use a password of 8–72 bytes')"
      continue
    fi
    read_secret "$(mili_text '再次输入密码' 'Repeat the password')" || return 1
    if [ "$SECRET_VAL" = "$new_password" ]; then
      break
    fi
    msg_err "$(mili_text '两次输入的密码不同' 'The passwords did not match')"
  done
  local result rc
  result=$(printf '%s\n' "$new_password" | panel_cli --set-admin-stdin "$NEW_USER")
  rc=$?
  new_password='' SECRET_VAL=''
  [ "$rc" -eq 0 ] || return "$rc"
  show_changed_login "$result"
}

action_set_admin() {
  read_panel_meta
  choose_admin "$META_USER"
}

print_panel_urls() {
  if [ -z "$META_HOST" ]; then detect_ips;fi
  if [ -n "$META_TLS_DOMAIN" ] && [ "${META_TLS_PORT:-0}" -gt 0 ]; then
    suffix=":$META_TLS_PORT"
    [ "$META_TLS_PORT" != 443 ] || suffix=""
    printf '  %s  %bhttps://%s%s%s%b\n' "$(mili_text '面板地址  ' 'Panel URL')" "$C_GREEN" "$META_TLS_DOMAIN" "$suffix" "$META_PATH" "$C_RESET"
    return
  fi
  printf '  %s  %bhttp://%s:%s%s%b\n' "$(mili_text '面板地址  ' 'Panel URL')" "$C_GREEN" "${META_HOST:-$IP_V4}" "$META_PORT" "$META_PATH" "$C_RESET"
  if [ -z "$META_HOST" ] && [ -n "$IP_V6" ]; then
    printf '  IPv6  %bhttp://[%s]:%s%s%b\n' "$C_GREEN" "$IP_V6" "$META_PORT" "$META_PATH" "$C_RESET"
  fi
}

configure_https() {
  require_root || return 1
  read_panel_meta
  if ! panel_cli --check-port 80 >/dev/null 2>&1; then
    msg_warn "$(mili_text '80 端口已被占用，已跳过证书申请。原服务保持运行。' 'Port 80 is busy. Skipping certificate issuance. Existing services are unchanged.')"
    return 1
  fi
  printf '%s [%s]  ' "$(mili_text '输入已解析到这台服务器的域名' 'Enter a hostname pointing to this server')" "$META_TLS_DOMAIN" >&2
  IFS= read -r tls_domain || return 1
  tls_domain="${tls_domain:-$META_TLS_DOMAIN}"
  [ -n "$tls_domain" ] || return 1
  tls_port="$META_TLS_PORT"
  if [ "${tls_port:-0}" -eq 0 ]; then
    tls_port=8443
    [ "$META_PORT" != 8443 ] || tls_port=9443
    while ! panel_cli --check-port "$tls_port" >/dev/null 2>&1; do
      printf '%s %s. %s ' "$(mili_text 'HTTPS 端口不可用' 'HTTPS port unavailable')" "$tls_port" "$(mili_text '输入其他端口，或回车跳过' 'Enter a different port or press Enter to skip')" >&2
      IFS= read -r tls_port || return 1
      [ -n "$tls_port" ] || return 1
    done
  fi
  printf '%s\n' "$(mili_text '正在向 Let’s Encrypt 申请证书，请确认公网可以访问 TCP 80' 'Requesting a Let’s Encrypt certificate. TCP port 80 must be reachable from the internet')" >&2
  if ! panel_cli --issue-panel-cert "$tls_domain" --https-port "$tls_port"; then
    msg_warn "$(mili_text '申请失败，未更改当前访问方式。请检查域名解析和 80 端口。' 'Certificate request failed. Check DNS and port 80. The current access method is unchanged.')"
    return 1
  fi
}

open_panel_port() {
  listen_port="$1"
  case "$listen_port" in ''|0|*[!0-9]*) return 0 ;; esac
  if uses_1panel_firewall; then return 0; fi
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -qi '^Status: active'; then
    ufw allow "$listen_port/tcp" >/dev/null 2>&1 || true
  elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --permanent --add-port="$listen_port/tcp" >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
  fi
}

action_https() {
  configure_https || return 1
  read_panel_meta
  open_panel_port "$META_TLS_PORT"
  svc_restart && wait_for_panel && action_show_info
}

action_host() {
  require_root || return 1
  if [ "$#" -gt 1 ]; then msg_err 'mili host [IP|domain|auto]'; return 1; fi
  if [ "$#" -eq 0 ]; then
    printf '%s  ' "$(mili_text '公网 IP 或域名（auto 恢复自动检测，回车取消）' 'Public IP or domain (auto to detect, Enter to cancel)')"
    IFS= read -r new_host || return 1
    [ -n "$new_host" ] || return 0
  else
    new_host=$1
    [ -n "$new_host" ] || return 1
  fi
  panel_cli --set-host "$new_host" || { msg_err "$(mili_text '地址无效或保存失败，请仅输入域名或 IP' 'Cannot save address. Enter just an IP or domain')";return 1; }
  read_panel_meta
  if [ -n "$META_TLS_DOMAIN" ]; then
    printf '  %s\n' "$(mili_text 'HTTPS 仍使用证书域名。已更新 HTTP 地址。' 'HTTPS still uses the certificate domain. HTTP address updated.')"
  fi
  print_panel_urls
}

action_port_path() {
  read_panel_meta
  printf "%s: " "$T_PORT_IN"
  IFS= read -r NEW_PORT || return 1
  printf "%s: " "$T_PATH_IN"
  IFS= read -r NEW_PATH || return 1
  # Validate both fields before changing either persisted value. The Go flags
  # parse leading zeroes as octal, so always pass a decimal port.
  case "$NEW_PORT" in
    '' ) ;;
    *[!0-9]*|??????*) msg_err "$T_INVALID";return 1 ;;
    *) NEW_PORT=$(printf '%s' "$NEW_PORT" | sed 's/^0*//')
       if [ -z "$NEW_PORT" ] || [ "$NEW_PORT" -gt 65535 ]; then msg_err "$T_INVALID";return 1;fi
       if [ "$NEW_PORT" = "$META_PORT" ]; then NEW_PORT=''
       elif ! panel_cli --check-port "$NEW_PORT" >/dev/null 2>&1; then
         msg_err "$(mili_text '端口不可用，原配置已保留' 'Port unavailable, settings unchanged') ($NEW_PORT)";return 1
       fi ;;
  esac
  if [ -n "$NEW_PATH" ]; then
    NEW_PATH="/${NEW_PATH#/}"
    if ! printf '%s\n' "$NEW_PATH" | grep -Eq '^/[a-zA-Z0-9_-]{3,}$'; then msg_err "$T_INVALID";return 1;fi
    if [ "$NEW_PATH" = "$META_PATH" ]; then NEW_PATH='';fi
  fi
  if [ -z "$NEW_PORT$NEW_PATH" ]; then return 0;fi
  if [ -n "$NEW_PORT" ]; then
    panel_cli --set-port "$NEW_PORT" || return 1
    if [ -n "$CONFIG_FILE" ] && [ -f "$CONFIG_FILE" ]; then
      if grep -q '^[[:space:]]*listen:' "$CONFIG_FILE"; then
        sed -i "s|^[[:space:]]*listen:.*|listen: \":${NEW_PORT}\"|" "$CONFIG_FILE" || return 1
      else
        printf 'listen: ":%s"\n' "$NEW_PORT" >> "$CONFIG_FILE" || return 1
      fi
    fi
    if [ "$(detect_init)" != docker ] && ! uses_1panel_firewall; then fw_allow_port "$NEW_PORT" >/dev/null 2>&1 || true;fi
  fi
  if [ -n "$NEW_PATH" ]; then panel_cli --set-path "$NEW_PATH" || return 1;fi
  if [ "$(detect_init)" = docker ]; then
    msg_warn "$(mili_text '已保存，请在宿主机执行 mili-docker restart' 'Saved. Run mili-docker restart on the host')"
  else
    svc_restart && action_show_info
  fi
}

action_unlock() {
  printf "%s\n%s: " "$T_UNLOCK_Q" "$T_PROMPT"
  read -r SUB
  case "$SUB" in
    1) panel_cli --disable-2fa && msg_ok "$T_OK" ;;
    2) panel_cli --clear-whitelist && msg_ok "$T_OK" ;;
    3) panel_cli --disable-2fa && panel_cli --clear-whitelist && msg_ok "$T_OK" ;;
    *) msg_warn "$T_CANCEL" ;;
  esac
}

action_backup_restore() {
  printf "%s\n%s: " "$T_BK_Q" "$T_PROMPT"
  read -r SUB
  case "$SUB" in
    1)
      DEF_FILE="${DATA_DIR}/backups/Mili-UI-backup-$(date +%Y%m%d-%H%M%S).json"
      printf "%s [%s]: " "$T_BK_FILE" "$DEF_FILE"
      read -r FPATH
      [ -z "$FPATH" ] && FPATH="$DEF_FILE"
      panel_cli --backup "$FPATH" && msg_ok "$FPATH" || msg_err "$T_FAIL"
      ;;
    2)
      printf "%s: " "$T_BK_FILE"
      read -r FPATH
      [ -z "$FPATH" ] && { msg_warn "$T_CANCEL"; return 0; }
      panel_cli --restore "$FPATH" && msg_ok "$T_OK" || msg_err "$T_FAIL"
      ;;
    *) msg_warn "$T_CANCEL" ;;
  esac
}

action_bbr() {
  require_root || return 1
  if [ "$(detect_init)" = "docker" ]; then
    msg_warn "$T_CONTAINER_HINT"
    printf "sysctl -w net.core.default_qdisc=fq net.ipv4.tcp_congestion_control=bbr\n"
    return 0
  fi
  mkdir -p /etc/sysctl.d
  cat > /etc/sysctl.d/99-openmili-bbr.conf <<'EOF'
net.core.default_qdisc=fq
net.ipv4.tcp_congestion_control=bbr
net.ipv4.ip_forward=1
net.ipv6.conf.all.forwarding=1
EOF
  if sysctl --system >/dev/null 2>&1 || sysctl -p /etc/sysctl.d/99-openmili-bbr.conf >/dev/null 2>&1; then
    CUR_CC="$(sysctl -n net.ipv4.tcp_congestion_control 2>/dev/null || echo unknown)"
    msg_ok "TCP congestion control = ${CUR_CC}"
  else
    msg_err "$T_FAIL"
  fi
}

fw_allow_port() {
  P="$1"
  PROTO="tcp"
  case "$P" in */udp) PROTO="udp"; P="${P%/udp}" ;; */tcp) PROTO="tcp"; P="${P%/tcp}" ;; esac
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -qi '^Status: active$'; then
    ufw allow "${P}/${PROTO}"
  elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --permanent --add-port="${P}/${PROTO}" && firewall-cmd --reload
  elif command -v iptables >/dev/null 2>&1; then
    iptables -I INPUT -p "$PROTO" --dport "$P" -j ACCEPT
  else
    return 1
  fi
}

fw_remove_port() {
  P="$1"
  PROTO="tcp"
  case "$P" in */udp) PROTO="udp"; P="${P%/udp}" ;; */tcp) PROTO="tcp"; P="${P%/tcp}" ;; esac
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -qi '^Status: active$'; then
    ufw delete allow "${P}/${PROTO}"
  elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --permanent --remove-port="${P}/${PROTO}" && firewall-cmd --reload
  elif command -v iptables >/dev/null 2>&1; then
    iptables -D INPUT -p "$PROTO" --dport "$P" -j ACCEPT
  else
    return 1
  fi
}

action_firewall() {
  require_root || return 1
  printf "%s\n%s: " "$T_FW_Q" "$T_PROMPT"
  read -r SUB
  case "$SUB" in
    1)
      printf "%s: " "$T_FW_PORT"
      read -r P
      [ -n "$P" ] && fw_allow_port "$P" && msg_ok "$T_OK ($P)" || msg_err "$T_FAIL"
      ;;
    2)
      printf "%s: " "$T_FW_PORT"
      read -r P
      [ -n "$P" ] && fw_remove_port "$P" && msg_ok "$T_OK ($P)" || msg_err "$T_FAIL"
      ;;
    3)
      if command -v ufw >/dev/null 2>&1; then ufw status numbered || true
      elif command -v firewall-cmd >/dev/null 2>&1; then firewall-cmd --list-all || true
      elif command -v iptables >/dev/null 2>&1; then iptables -L INPUT -n --line-numbers | head -n 30
      else msg_warn "No firewall tool detected"; fi
      ;;
    *) msg_warn "$T_CANCEL" ;;
  esac
}

verified_release_asset() {
  local release_base="$1" staging="$2" asset="$3" expected
  if [ ! -f "$staging/checksums.txt" ]; then
    curl -fsSL "$release_base/checksums.txt" -o "$staging/checksums.txt" --connect-timeout 15 --retry 2 --max-time 60 || return 1
  fi
  expected="$(awk -v asset="$asset" '{ sub(/\r$/, "", $2) } ($2 == asset || $2 == ("*" asset)) && length($1) == 64 && $1 !~ /[^0-9a-fA-F]/ {
    hash = $1; matches++
  } END { if (matches != 1) exit 1; print hash }' "$staging/checksums.txt")" || return 1
  curl -fsSL "$release_base/$asset" -o "$staging/$asset" --connect-timeout 15 --retry 2 --max-time 300 || return 1
  (cd "$staging" && printf '%s  %s\n' "$expected" "$asset" | sha256sum -c -)
}

verified_singbox() {
  local version="$1" arch="$2" staging="$3" mirror="$4" expected="$5" asset folder actual
  printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || return 1
  case "$expected" in *[!0-9a-fA-F]*) return 1 ;; esac
  [ "${#expected}" -eq 64 ] || return 1
  folder="sing-box-$version-linux-$arch"
  asset="$folder.tar.gz"
  curl -fsSL --connect-timeout 12 --max-time 300 --retry 2 "${mirror}https://github.com/SagerNet/sing-box/releases/download/v$version/$asset" -o "$staging/$asset" || return 1
  (cd "$staging" && printf '%s  %s\n' "$expected" "$asset" | sha256sum -c -) || return 1
  tar -xzf "$staging/$asset" -C "$staging" "$folder/sing-box" || return 1
  [ -f "$staging/$folder/sing-box" ] && [ ! -L "$staging/$folder/sing-box" ] || return 1
  chmod 0755 "$staging/$folder/sing-box" || return 1
  actual="$("$staging/$folder/sing-box" version 2>/dev/null | awk 'NR==1 {print $3}')"
  [ "${actual#v}" = "$version" ]
}

# Reading a cached menu status does not contact GitHub or delay menu startup.
release_field() { printf '%s\n' "$UPDATE_STATUS" | sed -n "s/^$1=//p" | head -n 1; }

# Only the version string crosses the CLI boundary. Selection here applies to
# this invocation, leaving the web preference in place for the next update.
choose_core_version() {
  local preferred="$1" current="$2" versions choice selected label
  case "$preferred" in
    latest) label="$(mili_text '跟随最新稳定版' 'Latest stable')" ;;
    keep) label="$(mili_text '保持当前版本' 'Keep current version')" ;;
    *) label="v${preferred#v}" ;;
  esac
  printf '\n  sing-box · %s %s\n' "$(mili_text '当前版本' 'Installed')" "$current" >&2
  if versions="$(panel_cli --list-singbox 2>/dev/null)" && [ -n "$versions" ]; then
    printf '%s\n' "$versions" | awk -v current="v${current#v}" -v mark="$(mili_text '当前' 'installed')" \
      '{printf "  %2d. %-16s %s\n",NR,$0,($0==current ? "(" mark ")" : "")}' >&2
  else
    versions=''
    msg_warn "$(mili_text '无法获取版本列表，可直接输入版本号。' 'List unavailable. You can still enter an exact version.')" >&2
  fi
  printf '  L. %s    K. %s    0. %s\n' "$(mili_text '最新稳定版' 'Latest stable')" "$(mili_text '跳过内核' 'Skip core')" "$(mili_text '取消更新' 'Cancel')" >&2
  while :; do
    printf '  %s [%s] ' "$(mili_text '输入序号或版本号，回车使用默认值' 'Choose a number or version, Enter for default')" "$label" >&2
    IFS= read -r choice || return 1
    case "$choice" in
      '') selected="$preferred" ;;
      0) selected=cancel ;;
      l|L|latest) selected=latest ;;
      k|K|keep) selected=keep ;;
      [1-9]|1[0-2]) selected="$(printf '%s\n' "$versions" | sed -n "${choice}p")" ;;
      *) selected=''
         if printf '%s\n' "$choice" | grep -Eq '^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then selected="$choice"; fi ;;
    esac
    if [ -n "$selected" ]; then printf '%s\n' "$selected";return 0; fi
    msg_warn "$(mili_text '请输入列表中的序号或完整版本号。' 'Enter a listed number or a full version.')" >&2
  done
}

confirm_core_downgrade() {
  local answer
  if [ ! -t 0 ]; then
    msg_err "$(mili_text '降级需要在交互式终端确认。' 'A downgrade requires interactive confirmation.')"
    return 1
  fi
  printf '  sing-box %s → v%s\n  %s [%s] ' "$1" "$2" "$(mili_text '降级可能导致配置不兼容，请再次输入目标版本号确认' 'An older core may be incompatible. Type the target version again')" "$2" >&2
  IFS= read -r answer && [ "${answer#v}" = "$2" ]
}

show_update_status() {
  local component name state latest current message
  for component in PANEL CORE; do
    state="$(release_field "${component}_STATE")"
    latest="$(release_field "${component}_LATEST")"
    current="$(release_field "${component}_CURRENT")"
    if [ "$component" = PANEL ]; then name=Mili-UI; else name=sing-box; fi
    case "$state" in
      available) message="$(mili_text '有新版本' 'Update available')" ;;
      current) message="$(mili_text '已是最新' 'Up to date')" ;;
      ahead) message="$(mili_text '高于稳定版' 'Ahead of stable')" ;;
      missing) message="$(mili_text '未安装' 'Not installed')" ;;
      unknown) message="$(mili_text '本地版本不可比' 'Unversioned build')" ;;
      error)
        if [ "$(release_field "${component}_PROBLEM")" = unpublished ]; then
          message="$(mili_text '未找到公开发行版' 'No public release found')"
        else message="$(mili_text '检测失败，请稍后重试' 'Check failed, retry later')"; fi ;;
      *) continue ;;
    esac
    [ "${1:-}" != brief ] || [ "$state" = available ] || continue
    printf '  %s  %s → %s  %s\n' "$name" "$current" "$latest" "$message"
  done
}

check_updates() {
  UPDATE_STATUS="$(panel_cli --check-updates)" || return 1
  [ -n "$(release_field PANEL_STATE)" ] && [ -n "$(release_field CORE_STATE)" ] || return 1
  show_update_status
}

# Do not pass data from the network to a shell parser. The local binary parses
# release metadata and supplies validated scalar fields, and we verify each asset.
action_update() (
  require_root || return 1
  local arch mirror release_base asset staging target install_root init_mode mode panel core
  local version digest core_path core_arch candidate current expected actual result menu_path edition
  local requested reply menu_asset
  mode="${1:-all}"
  if [ "$#" -gt 2 ] || { [ "$#" = 2 ] && { [ "$mode" = panel ] || [ -z "$2" ]; }; }; then msg_err 'mili update [panel|core|all] [version|latest|keep]';return 1; fi
  case "$mode" in all|panel|core) ;; *) msg_err 'mili update [panel|core|all] [version|latest|keep]'; return 1 ;; esac
  requested="${2:-$SINGBOX_VERSION}"
  init_mode="$(detect_init)"
  if [ "$init_mode" = docker ]; then msg_warn "$T_CONTAINER_HINT"; return 1; fi
  arch="$(detect_arch)"
  [ "$arch" != unknown ] || { msg_err 'Unsupported architecture'; return 1; }
  core_arch="$arch"
  [ ! -f /etc/alpine-release ] || core_arch="$arch-musl"
  target="$PANEL_BIN"
  [ -x "$target" ] || { msg_err 'openmili-panel binary not found'; return 1; }
  install_root="$(dirname "$target")"
  menu_path=/usr/local/bin/mili
  mirror="${OPENMILI_MIRROR:-$saved_mirror}"
  check_updates || return 1
  panel=0 core=0
  if [ "$mode" != core ]; then
    case "$(release_field PANEL_STATE)" in
      available) panel=1 ;;
      unknown) [ "$mode" != panel ] || panel=1 ;;
      error) [ "$mode" != panel ] || return 1 ;;
    esac
  fi
  if [ "$mode" != panel ]; then
    if [ ! -f "$install_root/.mili-bundled-core" ] || [ "$SINGBOX_BIN" != "$install_root/sing-box" ]; then
      msg_warn "$(mili_text '跳过外部管理的内核，请使用原安装方式更新。' 'External core skipped. Use the original installation method.')"
      [ "$mode" != core ] || return 1
    else
      current="$(release_field CORE_CURRENT)"
      if [ -z "$requested" ]; then
        requested="$(panel_cli --core-update-target)" || return 1
        [ -n "$requested" ] || return 1
      fi
      if [ -t 0 ] && [ "$#" -lt 2 ]; then
        requested="$(choose_core_version "$requested" "$current")" || return 1
        if [ "$requested" = cancel ]; then msg_warn "$T_CANCEL";return 0;fi
      fi
      case "$requested" in
        keep) msg_ok "$(mili_text '保持当前 sing-box 版本。' 'Keeping current sing-box version.')" ;;
        latest)
          case "$(release_field CORE_STATE)" in
            available|missing)
              version="$(release_field CORE_LATEST)"; version="${version#v}"
              digest="$(release_field CORE_SHA256)"
              [ -n "$digest" ] || { msg_err 'Missing official sing-box SHA-256'; return 1; }
              if [ -n "${OPENMILI_SINGBOX_SHA256:-}" ] && [ "$digest" != "$(printf '%s' "$OPENMILI_SINGBOX_SHA256" | tr A-F a-f)" ]; then msg_err 'sing-box checksum mismatch';return 1; fi
              core=1 ;;
            error|unknown) [ "$mode" != core ] || return 1 ;;
          esac ;;
        *)
          case "$requested" in *[!v0-9.]*) msg_err 'Invalid sing-box version';return 1 ;; esac
          if ! printf '%s\n' "$requested" | grep -Eq '^v?[0-9]+\.[0-9]+\.[0-9]+$'; then msg_err 'Invalid sing-box version';return 1;fi
          if [ "${current#v}" != "${requested#v}" ]; then
            result="$(panel_cli --resolve-singbox "$requested")" || return 1
            version="${result%% *}" digest="${result#* }"
            [ "$version" = "${requested#v}" ] || { msg_err 'sing-box version mismatch';return 1; }
            case "$(panel_cli --compare-release "$current,$version")" in
              available) core=1 ;;
              current) ;;
              ahead) confirm_core_downgrade "$current" "$version" || { msg_warn "$T_CANCEL";return 1; };core=1 ;;
              *)
                if [ ! -e "$SINGBOX_BIN" ]; then core=1
                else msg_err "$(mili_text '无法确认当前内核版本，已取消更新。' 'Cannot verify the installed core version. Update cancelled.')";return 1;fi ;;
            esac
          fi ;;
      esac
    fi
  fi
  if [ "$panel$core" = 00 ]; then
    if [ "$mode" = all ] && { [ "$(release_field PANEL_STATE)" = error ] || { [ "$requested" = latest ] && [ "$(release_field CORE_STATE)" = error ]; }; }; then return 1; fi
    msg_ok "$(mili_text '没有需要安装的新版本。' 'No newer version to install.')";return 0
  fi
  if [ "$core" = 1 ]; then printf '  sing-box  %s → v%s\n' "$current" "$version"; fi
  if [ "$panel" = 1 ]; then printf '  Mili-UI   %s → %s\n' "$(release_field PANEL_CURRENT)" "$(release_field PANEL_LATEST)"; fi
  if [ -t 0 ]; then
    printf '%s [y/N] ' "$(mili_text '升级将重启面板，是否继续？' 'Install updates and restart the panel?')"
    IFS= read -r reply || return 1
    case "$reply" in y|Y|yes|YES) ;; *) msg_warn "$T_CANCEL";return 0 ;; esac
  fi
  staging="$(mktemp -d "$install_root/.mili-update.XXXXXX")" || return 1
  trap 'rm -rf -- "$staging"' EXIT
  candidate="$target"
  core_path="$SINGBOX_BIN"
  if [ "$panel" = 1 ]; then
    release_base="$(release_field PANEL_BASE)"
    case "$release_base" in
      https://github.com/*) release_base="${mirror}${release_base}" ;;
      https://*) ;;
      *) msg_err 'Invalid panel release source'; return 1 ;;
    esac
    edition="$(release_field PANEL_EDITION)"
    # Reports from installations predating Lite have no edition field.
    case "${edition:-full}" in
      full) edition=full; asset="openmili-panel-linux-$arch" ;;
      lite) asset="openmili-panel-lite-linux-$arch" ;;
      *) msg_err 'Unknown panel edition'; return 1 ;;
    esac
    if ! verified_release_asset "${release_base%/}" "$staging" "$asset"; then
      msg_err "$(mili_text '下载失败或发行文件校验未通过' 'Release download or integrity check failed')";return 1
    fi
    menu_asset=mili.sh
    if ! grep -Eq '[[:space:]]\*?mili\.sh$' "$staging/checksums.txt"; then menu_asset=openmili.sh; fi
    if ! verified_release_asset "${release_base%/}" "$staging" "$menu_asset"; then
      msg_err "$(mili_text '下载失败或发行文件校验未通过' 'Release download or integrity check failed')";return 1
    fi
    candidate="$staging/$asset"
    chmod 0755 "$candidate" || return 1
    [ "$("$candidate" --edition 2>/dev/null)" = "$edition" ] || { msg_err 'Panel edition mismatch'; return 1; }
    actual="$("$candidate" --version | awk 'NR==1 {print $2}')"
    expected="$(release_field PANEL_LATEST)"
    [ "${actual#v}" = "${expected#v}" ] || { msg_err 'Panel version mismatch';return 1; }
    sh -n "$staging/$menu_asset" || return 1
  fi
  if [ "$core" = 1 ]; then
    verified_singbox "$version" "$core_arch" "$staging" "$mirror" "$digest" || { msg_err "$(mili_text '内核下载或校验未通过' 'Core download or integrity check failed')";return 1; }
    core_path="$staging/sing-box-$version-linux-$core_arch/sing-box"
  fi
  if [ -n "$core_path" ]; then
    if [ -n "$CONFIG_FILE" ]; then
      result="$("$candidate" --config "$CONFIG_FILE" --singbox-bin "$core_path" --check-core)" || return 1
    else
      result="$("$candidate" --data-dir "$DATA_DIR" --singbox-bin "$core_path" --check-core)" || return 1
    fi
    printf '%s\n' "$result" | grep -qx 'OK SINGBOX_CHECK' || { msg_err 'Configuration check failed';return 1; }
  fi
  # Stage and preserve the previous files before the first replacement.
  if [ "$panel" = 1 ]; then
    cp -p "$target" "$staging/panel.old" && cp -p "$menu_path" "$staging/cli.old" || return 1
  fi
  if [ "$core" = 1 ] && [ -f "$install_root/sing-box" ]; then cp -p "$install_root/sing-box" "$staging/core.old" || return 1; fi
  replace_asset() {
    local temp_file
    temp_file="$(mktemp "$2.new.XXXXXX")" || return 1
    if ! install -m 0755 "$1" "$temp_file" || ! mv -f "$temp_file" "$2"; then rm -f -- "$temp_file";return 1;fi
  }
  apply_update() {
    if [ "$core" = 1 ]; then replace_asset "$core_path" "$install_root/sing-box" || return 1; fi
    if [ "$panel" = 1 ]; then
      replace_asset "$candidate" "$target" && replace_asset "$staging/$menu_asset" "$menu_path" || return 1
      if [ -n "$CONFIG_FILE" ]; then panel_cli --register-install "$init_mode" || return 1; fi
    fi
    svc_restart && wait_for_panel || return 1
    # A responding HTTP port alone does not prove the upgraded core started.
    if [ -n "$core_path" ]; then
      curl -fsS --max-time 3 "http://127.0.0.1:$META_PORT/api/v1/health" | grep -Fq '"core":"applied"' || return 1
    fi
    return 0
  }
  if ! apply_update; then
    msg_err "$(mili_text '升级未成功，正在恢复原程序。' 'Update failed. Restoring previous files.')"
    if [ "$panel" = 1 ]; then replace_asset "$staging/panel.old" "$target" && replace_asset "$staging/cli.old" "$menu_path" || return 1; fi
    if [ "$core" = 1 ]; then
      if [ -f "$staging/core.old" ]; then replace_asset "$staging/core.old" "$install_root/sing-box" || return 1
      else rm -f -- "$install_root/sing-box"; fi
    fi
    svc_restart && wait_for_panel
    return 1
  fi
  msg_ok "$(mili_text '更新完成' 'Update complete')"
)

action_uninstall() {
  require_root || return 1
  printf '%s [y/N]  ' "$(mili_text '确认停止并卸载 Mili-UI？默认保留数据和备份。' 'Stop and uninstall Mili-UI? Data and backups are kept by default.')"
  IFS= read -r answer || answer=''
  case "$answer" in y|Y|yes|YES) ;; *) msg_warn "$T_CANCEL";return 0;; esac
  mode=keep
  printf '%s  ' "$(mili_text '回车保留数据。如需永久删除面板数据和备份，输入 DELETE' 'Enter to keep data. Type DELETE to permanently erase panel data and backups')"
  IFS= read -r answer || answer=''
  if [ "$answer" = DELETE ];then mode=purge;fi
  panel_cli --remove-managed-install "$mode" || return 1
  msg_ok "$(mili_text 'Mili-UI 已卸载' 'Mili-UI has been removed')"
  exit 0
}

action_choose_lang() {
  printf "\n%b%s%b\n" "$C_CYAN" "$T_LANG_TITLE" "$C_RESET"
  printf "  1) 简体中文 (zh-CN)\n  2) 繁體中文 (zh-TW)\n  3) English  (en-US)\n  4) 日本語   (ja-JP)\n  5) 한국어   (ko-KR)\n  6) Русский  (ru-RU)\n  7) Español  (es-ES)\n"
  printf "%s [1-7]: " "$T_PROMPT"
  read -r L_IN
  NEXT_L="$(normalize_lang "$L_IN")"
  if [ -n "$NEXT_L" ]; then
    save_lang "$NEXT_L"
    msg_ok "Language -> $UI_LANG"
  else
    msg_warn "$T_INVALID"
  fi
}

render_menu() {
  read_panel_meta
  UPDATE_STATUS="$(panel_cli --cached-updates 2>/dev/null || true)"
  local health=''
  if is_panel_running; then
    P_ST="$C_GREEN● $T_RUN$C_RESET"
    health=$(panel_health || true)
  else
    P_ST="$C_RED● $T_STOP$C_RESET"
  fi
  case "$health" in
    *'"core":"applied"'*) C_ST="$C_GREEN● $T_RUN$C_RESET" ;;
    *'"core":"pending"'*) C_ST="$C_YELLOW● $(mili_text '配置待应用' 'Pending')$C_RESET" ;;
    *'"core":"dry-run"'*) C_ST="$C_YELLOW○ $T_MISS$C_RESET" ;;
    *) if [ -z "$SINGBOX_BIN" ]; then C_ST="$C_YELLOW○ $T_MISS$C_RESET"
       elif is_panel_running; then C_ST="$C_YELLOW○ $(mili_text '状态未知' 'Unknown')$C_RESET"
       else C_ST="$C_YELLOW● $T_STOP$C_RESET";fi ;;
  esac
  if [ -n "$SB_VER" ]; then C_ST="$C_ST ($SB_VER)"; fi

  if [ -t 1 ] && [ -n "$C_RESET" ]; then clear 2>/dev/null || true;fi
  menu_header
  menu_line
  printf '  %s  %b     %s  %b\n' "$T_PANEL" "$P_ST" "$T_CORE" "$C_ST"
  printf '  %s  %s     %s  %s\n' "$T_NODES" "$META_NODES" "$T_SUBS" "$META_SUBS"
  print_panel_urls
  show_update_status brief
  menu_section "$T_SEC_SEC"
  menu_item 1 "$T_M6"
  menu_item 2 "$T_M8"
  menu_item A "$(mili_text '修改面板地址' 'Change panel address')"
  if [ "${MILI_CONTAINER:-}" = 1 ]; then
    printf '  %s\n' "$(mili_text '容器管理请在宿主机运行 mili-docker' 'Run mili-docker on the host to manage the container')"
  else
    menu_item 3 "$(mili_text '申请或续签 HTTPS 证书' 'Request or renew HTTPS')"
  fi
  menu_section "$(mili_text '更新与维护' 'Maintenance')"
  menu_item U "$(mili_text '检查更新' 'Check for updates')"
  if [ "${MILI_CONTAINER:-}" != 1 ]; then menu_item 4 "$T_M14"; fi
  if [ "$SHOW_MORE" -eq 1 ]; then
    menu_section "$T_SEC_SVC"
    if [ "${MILI_CONTAINER:-}" != 1 ]; then menu_item 6 "$T_M1"; menu_item 7 "$T_M2"; menu_item 8 "$T_M3"; fi
    menu_item 9 "$T_M4"
    menu_item 10 "$T_M5"
    menu_section "$T_SEC_SYS"
    menu_item 11 "$T_M7"
    menu_item 12 "$T_M9"
    menu_item 13 "$T_M10"
    menu_item 14 "$T_M11"
    if [ "${MILI_CONTAINER:-}" != 1 ]; then menu_item 15 "$T_M13"; menu_item 16 "$T_M12"; fi
    menu_item 17 "$T_M16 ($UI_LANG)"
    menu_item M "$(mili_text '收起更多选项' 'Collapse options')"
  else
    menu_item M "$T_SEC_SVC / $T_SEC_SYS"
  fi
  menu_line
  if [ "${MILI_CONTAINER:-}" != 1 ]; then printf '  %b[5]  %s%b\n' "$C_RED" "$T_M15" "$C_RESET"; fi
  menu_item 0 "$T_M0"
}

pause_menu() {
  printf "\n%b%s%b" "$C_DIM" "$T_PAUSE" "$C_RESET"
  read -r _PAUSE || true
}

interactive_loop() {
  SHOW_MORE=0
  while true; do
    render_menu
    printf '\n  %b›%b  %s  ' "$C_ACCENT" "$C_RESET" "$T_PROMPT"
    if ! read -r CHOICE; then
      printf "\n"
      break
    fi
    case "${MILI_CONTAINER:-}:$CHOICE" in
      1:3|1:4|1:5|1:6|1:7|1:8|1:15|1:16) msg_warn "$T_CONTAINER_HINT"; pause_menu; continue ;;
    esac
    case "$CHOICE" in
      m|M) SHOW_MORE=$((1 - SHOW_MORE)) ;;
      1) action_show_info; pause_menu ;;
      a|A) action_host; pause_menu ;;
      2) action_set_admin; pause_menu ;;
      3) action_https; pause_menu ;;
      u|U) check_updates; pause_menu ;;
      4) action_update; pause_menu ;;
      5) action_uninstall; pause_menu ;;
      6) svc_start; pause_menu ;;
      7) svc_stop; pause_menu ;;
      8) svc_restart; pause_menu ;;
      9) svc_status_logs; pause_menu ;;
      10) action_reload_core; pause_menu ;;
      11) action_reset_admin; pause_menu ;;
      12) action_port_path; pause_menu ;;
      13) action_unlock; pause_menu ;;
      14) action_backup_restore; pause_menu ;;
      15) action_firewall; pause_menu ;;
      16) action_bbr; pause_menu ;;
      17) action_choose_lang ;;
      '') continue ;;
      0|q|Q) printf "%s\n" "$T_BYE"; break ;;
      *) msg_warn "$T_INVALID"; sleep 1 ;;
    esac
  done
}

show_help() {
  printf "Mili-sing-box-ui (Mili-UI) CLI (%s)\n" "$UI_LANG"
  printf "Usage: mili [--lang zh-CN|zh-TW|en-US|ja-JP|ko-KR|ru-RU|es-ES] [command]\n"
  printf "Commands:\n"
  printf "  host [IP|domain|auto] Set the login URL host without a service restart\n"
  printf "  (empty)              Interactive terminal control menu\n"
  if [ "${MILI_CONTAINER:-}" = 1 ]; then
    printf '  %s\n' "$T_CONTAINER_HINT"
    printf '  info | passwd | reset-admin | reload | status | backup | restore | check-updates | lang\n'
    return
  fi
  printf "  start|stop|restart   Control openmili-panel service\n"
  printf "  status|log           Show service status & recent logs\n"
  printf "  reload               Compile & validate sing-box config and reload\n"
  printf "  info                 Show panel URLs, port, path, and counts\n"
  printf "  passwd               Change the administrator username and password\n"
  printf "  https                Request or renew the panel HTTPS certificate\n"
  printf "  reset-admin          Reset admin password to a random value\n"
  printf "  disable-2fa          Disable TOTP 2FA\n"
  printf "  clear-whitelist      Clear login IP whitelist\n"
  printf "  backup [file]        Export full JSON backup\n"
  printf "  restore <file>       Restore from JSON backup\n"
  printf "  bbr                  Enable TCP BBR optimization\n"
  printf "  check-updates        Check stable panel and sing-box releases only\n"
  printf "  versions             List recent stable sing-box releases for this server\n"
  printf "  update [panel|core|all] [version|latest|keep]  Update components, optionally choose sing-box\n"
  printf "  uninstall            Uninstall Mili-UI\n"
  printf "  lang [code]          Switch CLI language\n"
}

main() {
  case "${1:-}" in help|-h|--help) ;; *)
    if [ "$(id -u)" -ne 0 ] && [ -x /usr/local/bin/mili ] && command -v sudo >/dev/null 2>&1; then
      exec sudo -- /usr/local/bin/mili "$@"
    fi
    ;;
  esac
  detect_paths
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --lang|-l)
        shift
        [ "$#" -gt 0 ] && OPENMILI_LANG="$1" && shift
        ;;
      *) break ;;
    esac
  done
  init_lang

  CMD="${1:-}"
  [ "$#" -gt 0 ] && shift
  case "${MILI_CONTAINER:-}:$CMD" in
    1:start|1:stop|1:restart|1:update|1:uninstall|1:https|1:bbr) msg_warn "$T_CONTAINER_HINT"; return 1 ;;
  esac
  case "$CMD" in
    "") interactive_loop ;;
    start) svc_start ;;
    stop) svc_stop ;;
    restart) svc_restart ;;
    status|log|logs) svc_status_logs ;;
    reload|check) action_reload_core ;;
    info) action_show_info ;;
    host) action_host "$@" ;;
    setup-result) show_access "$@" ;;
    passwd) action_set_admin ;;
    https) action_https ;;
    setup-admin) action_set_admin ;;
    setup-https) configure_https ;;
    open-panel-port) require_root && open_panel_port "${1:-}" ;;
    reset-admin) action_reset_admin ;;
    disable-2fa) panel_cli --disable-2fa && msg_ok "$T_OK" ;;
    clear-whitelist) panel_cli --clear-whitelist && msg_ok "$T_OK" ;;
    backup)
      OUT_F="${1:-${DATA_DIR}/backups/Mili-UI-backup-$(date +%Y%m%d-%H%M%S).json}"
      panel_cli --backup "$OUT_F" && msg_ok "$OUT_F"
      ;;
    restore)
      [ "$#" -lt 1 ] && { msg_err "restore <file>"; exit 1; }
      panel_cli --restore "$1" && msg_ok "$T_OK"
      ;;
    bbr) action_bbr ;;
    check-updates) check_updates ;;
    versions|core-versions) panel_cli --list-singbox ;;
    update) action_update "$@" ;;
    uninstall) action_uninstall ;;
    lang)
      if [ "$#" -ge 1 ]; then
        NL="$(normalize_lang "$1")"
        [ -n "$NL" ] && { save_lang "$NL"; msg_ok "Language -> $UI_LANG"; } || { msg_err "$T_INVALID"; exit 1; }
      else
        action_choose_lang
      fi
      ;;
    help|-h|--help) show_help ;;
    *) msg_err "Unknown command: $CMD"; show_help; exit 1 ;;
  esac
}

main "$@"
