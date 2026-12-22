import fs from 'node:fs/promises'
import path from 'node:path'

const LOCALES_DIR = path.resolve('src/i18n/locales')
function stableStringify(obj) {
    return JSON.stringify(obj, null, 2) + '\n'
}

const newKeys = {
    en: {
    'MMseqs': 'MMseqs',
        'User SLA Analytics': 'User SLA Analytics',
        'No user SLA data available for the selected range.': 'No user SLA data available for the selected range.',
        'Request Routing': 'Request Routing',
        'JSON Configuration': 'JSON Configuration',
        'Model Performance Statistics': 'Model Performance Statistics',
        'Compare model-level latency, throughput, success rate and request volume over the selected time range.': 'Compare model-level latency, throughput, success rate and request volume over the selected time range.',
        'Select model': 'Select model',
        'Selected model throughput': 'Selected model throughput',
        'Top models by request volume': 'Top models by request volume',
        'No performance data available for the selected range.': 'No performance data available for the selected range.',
        'Group-level metrics for {{model}}': 'Group-level metrics for {{model}}',
        'No group performance data available for the selected model.': 'No group performance data available for the selected model.',
        'Overall average latency': 'Overall average latency',
        'Overall average success rate': 'Overall average success rate',
        'Model SLO Analytics': 'Model SLO Analytics',
        'Filter by model name': 'Filter by model name',
        'P99 Latency': 'P99 Latency',
        'P99 TTFT': 'P99 TTFT',
        'P99 TPOT': 'P99 TPOT',
        'P99 token output time': 'P99 token output time',
        'RPM': 'RPM',
        'TPM': 'TPM',
        'SLO': 'SLO',
        'No model SLO data available for the selected range.': 'No model SLO data available for the selected range.',
        'SLO TTFT threshold': 'SLO TTFT threshold',
        'SLO TTFT ≤ {{ms}} ms': 'SLO TTFT ≤ {{ms}} ms',
        'SLO TPOT threshold': 'SLO TPOT threshold',
        'SLO TPOT ≤ {{ms}} ms': 'SLO TPOT ≤ {{ms}} ms',
        'Sort by': 'Sort by',
        'Model SLA Analytics': 'Model SLA Analytics',
        'SLA': 'SLA',
        'Total Windows': 'Total Windows',
        'Error Windows': 'Error Windows',
        'Total Requests': 'Total Requests',
        'Failed Requests': 'Failed Requests',
        'No model SLA data available for the selected range.': 'No model SLA data available for the selected range.',
        'RPM/TPM Limits': 'RPM/TPM Limits',
        'Set per-minute request and token limits. More specific rules override less specific rules; 0 means unlimited.': 'Set per-minute request and token limits. More specific rules override less specific rules; 0 means unlimited.',
        'Apply to': 'Apply to',
        'Global default': 'Global default',
        'User group': 'User group',
        'User and model': 'User and model',
        'Target': 'Target',
        'Every user': 'Every user',
        'Select a user group': 'Select a user group',
        'Select a user': 'Select a user',
        'Select a model': 'Select a model',
        'Add rate limit': 'Add rate limit',
        'Add': 'Add',
        'Rate limit saved': 'Rate limit saved',
        'No rate limits configured': 'No rate limits configured',
    },
    zh: {
        'MMseqs': 'MMseqs',
        'User SLA Analytics': '用户 SLA 统计',
        'No user SLA data available for the selected range.': '所选时间范围内暂无用户 SLA 数据。',
        'Request Routing': '路由规则',
        'JSON Configuration': 'JSON 配置',
        'Model Performance Statistics': '模型性能统计',
        'Compare model-level latency, throughput, success rate and request volume over the selected time range.': '对比所选时间范围内各模型的延迟、吞吐、成功率与请求量。',
        'Select model': '选择模型',
        'Selected model throughput': '当前模型吞吐量',
        'Top models by request volume': '按请求量排序的热门模型',
        'No performance data available for the selected range.': '所选时间范围内暂无性能数据。',
        'Group-level metrics for {{model}}': '{{model}} 的分组指标',
        'No group performance data available for the selected model.': '当前所选模型暂无分组性能数据。',
        'Overall average latency': '整体平均延迟',
        'Overall average success rate': '整体平均成功率',
        'Model SLO Analytics': '模型 SLO 统计',
        'Filter by model name': '按模型名筛选',
        'P99 Latency': 'P99 时延',
        'P99 TTFT': 'P99 首字时延',
        'P99 TPOT': 'P99 TPOT',
        'P99 token output time': 'P99 单 Token 输出耗时',
        'RPM': 'RPM',
        'TPM': 'TPM',
        'SLO': 'SLO',
        'No model SLO data available for the selected range.': '所选时间范围内暂无模型 SLO 数据。',
        'SLO TTFT threshold': 'SLO 首字时延阈值',
        'SLO TTFT ≤ {{ms}} ms': 'SLO 首字 ≤ {{ms}} ms',
        'SLO TPOT threshold': 'SLO 单 Token 阈值',
        'SLO TPOT ≤ {{ms}} ms': 'SLO 单 Token ≤ {{ms}} ms',
        'Sort by': '排序方式',
        'Model SLA Analytics': '模型 SLA 统计',
        'SLA': 'SLA',
        'Total Windows': '总窗口数',
        'Error Windows': '错误窗口数',
        'Total Requests': '总请求数',
        'Failed Requests': '失败请求数',
        'No model SLA data available for the selected range.': '所选时间范围内暂无模型 SLA 数据。',
        'RPM/TPM Limits': 'RPM/TPM 限制',
        'Set per-minute request and token limits. More specific rules override less specific rules; 0 means unlimited.': '设置每分钟请求数和 Token 数限制。更具体的规则会覆盖较宽泛的规则，0 表示不限。',
        'Apply to': '应用范围',
        'Global default': '全局默认',
        'User group': '用户组',
        'User and model': '用户与模型',
        'Target': '目标',
        'Every user': '所有用户',
        'Select a user group': '选择用户组',
        'Select a user': '选择用户',
        'Select a model': '选择模型',
        'Add rate limit': '添加速率限制',
        'Add': '添加',
        'Rate limit saved': '速率限制已保存',
        'No rate limits configured': '尚未配置速率限制',
    },
    'zh-TW': {
        'User SLA Analytics': '使用者 SLA 統計',
        'No user SLA data available for the selected range.': '所選時間範圍內暫無使用者 SLA 資料。',
        'Model Performance Statistics': '模型效能統計',
        'Compare model-level latency, throughput, success rate and request volume over the selected time range.': '比較所選時間範圍內各模型的延遲、吞吐量、成功率與請求量。',
        'Select model': '選擇模型',
        'Selected model throughput': '目前模型吞吐量',
        'Top models by request volume': '按請求量排序的熱門模型',
        'No performance data available for the selected range.': '所選時間範圍內沒有可用的效能資料。',
        'Group-level metrics for {{model}}': '{{model}} 的群組指標',
        'No group performance data available for the selected model.': '目前所選模型沒有可用的群組效能資料。',
        'Overall average latency': '整體平均延遲',
        'Overall average success rate': '整體平均成功率',
        'Model SLO Analytics': '模型 SLO 統計',
        'Filter by model name': '按模型名稱篩選',
        'P99 Latency': 'P99 延遲',
        'P99 TTFT': 'P99 首字延遲',
        'P99 TPOT': 'P99 TPOT',
        'P99 token output time': 'P99 單 Token 輸出耗時',
        'RPM': 'RPM',
        'TPM': 'TPM',
        'SLO': 'SLO',
        'No model SLO data available for the selected range.': '所選時間範圍內沒有模型 SLO 資料。',
        'SLO TTFT threshold': 'SLO 首字延遲閾值',
        'SLO TTFT ≤ {{ms}} ms': 'SLO 首字 ≤ {{ms}} ms',
        'SLO TPOT threshold': 'SLO 單 Token 閾值',
        'SLO TPOT ≤ {{ms}} ms': 'SLO 單 Token ≤ {{ms}} ms',
        'Sort by': '排序方式',
        'Model SLA Analytics': '模型 SLA 統計',
        'SLA': 'SLA',
        'Total Windows': '總窗口數',
        'Error Windows': '錯誤窗口數',
        'Total Requests': '總請求數',
        'Failed Requests': '失敗請求數',
        'No model SLA data available for the selected range.': '所選時間範圍內沒有模型 SLA 資料。',
        'RPM/TPM Limits': 'RPM/TPM 限制',
        'Set per-minute request and token limits. More specific rules override less specific rules; 0 means unlimited.': '設定每分鐘請求數與 Token 數限制。較具體的規則會覆蓋較寬泛的規則，0 表示不限。',
        'Apply to': '套用範圍',
        'Global default': '全域預設',
        'User group': '使用者群組',
        'User and model': '使用者與模型',
        'Target': '目標',
        'Every user': '所有使用者',
        'Select a user group': '選擇使用者群組',
        'Select a user': '選擇使用者',
        'Select a model': '選擇模型',
        'Add rate limit': '新增速率限制',
        'Add': '新增',
        'Rate limit saved': '速率限制已儲存',
        'No rate limits configured': '尚未設定速率限制',
    },
    fr: {
        'MMseqs': 'MMseqs',
        'User SLA Analytics': 'Statistiques SLA utilisateur',
        'No user SLA data available for the selected range.': 'Aucune donnée SLA utilisateur pour la période sélectionnée.',
        'Request Routing': 'Routage des requêtes',
        'JSON Configuration': 'Configuration JSON',
        'Model Performance Statistics': 'Statistiques de performance des modèles',
        'Compare model-level latency, throughput, success rate and request volume over the selected time range.': 'Comparez la latence, le débit, le taux de réussite et le volume de requêtes des modèles sur la période sélectionnée.',
        'Select model': 'Sélectionner un modèle',
        'Selected model throughput': 'Débit du modèle sélectionné',
        'Top models by request volume': 'Modèles les plus sollicités par volume de requêtes',
        'No performance data available for the selected range.': 'Aucune donnée de performance n’est disponible pour la période sélectionnée.',
        'Group-level metrics for {{model}}': 'Métriques par groupe pour {{model}}',
        'No group performance data available for the selected model.': 'Aucune donnée de performance par groupe n’est disponible pour le modèle sélectionné.',
        'Overall average latency': 'Latence moyenne globale',
        'Overall average success rate': 'Taux de réussite moyen global',
        'Model SLO Analytics': 'Analyse SLO des modèles',
        'Filter by model name': 'Filtrer par nom de modèle',
        'P99 Latency': 'Latence P99',
        'P99 TTFT': 'TTFT P99',
        'P99 TPOT': 'TPOT P99',
        'P99 token output time': 'Temps de sortie de token P99',
        'RPM': 'RPM',
        'TPM': 'TPM',
        'SLO': 'SLO',
        'No model SLO data available for the selected range.': 'Aucune donnée SLO de modèle n’est disponible pour la période sélectionnée.',
        'SLO TTFT threshold': 'Seuil TTFT SLO',
        'SLO TTFT ≤ {{ms}} ms': 'SLO TTFT ≤ {{ms}} ms',
        'SLO TPOT threshold': 'Seuil TPOT SLO',
        'SLO TPOT ≤ {{ms}} ms': 'SLO TPOT ≤ {{ms}} ms',
        'Sort by': 'Trier par',
        'Model SLA Analytics': 'Analyse SLA des modèles',
        'SLA': 'SLA',
        'Total Windows': 'Fenêtres totales',
        'Error Windows': 'Fenêtres en erreur',
        'Total Requests': 'Requêtes totales',
        'Failed Requests': 'Requêtes échouées',
        'No model SLA data available for the selected range.': 'Aucune donnée SLA de modèle n’est disponible pour la période sélectionnée.',
        'RPM/TPM Limits': 'Limites RPM/TPM',
        'Set per-minute request and token limits. More specific rules override less specific rules; 0 means unlimited.': 'Définissez les limites de requêtes et de tokens par minute. Les règles les plus spécifiques prévalent ; 0 signifie illimité.',
        'Apply to': 'Appliquer à',
        'Global default': 'Valeur globale',
        'User group': 'Groupe d’utilisateurs',
        'User and model': 'Utilisateur et modèle',
        'Target': 'Cible',
        'Every user': 'Tous les utilisateurs',
        'Select a user group': 'Sélectionner un groupe',
        'Select a user': 'Sélectionner un utilisateur',
        'Select a model': 'Sélectionner un modèle',
        'Add rate limit': 'Ajouter une limite',
        'Add': 'Ajouter',
        'Rate limit saved': 'Limite enregistrée',
        'No rate limits configured': 'Aucune limite configurée',
    },
    ja: {
        'MMseqs': 'MMseqs',
        'User SLA Analytics': 'ユーザー SLA 統計',
        'No user SLA data available for the selected range.': '選択した期間のユーザー SLA データはありません。',
        'Request Routing': 'リクエストルーティング',
        'JSON Configuration': 'JSON 設定',
        'Model Performance Statistics': 'モデル性能統計',
        'Compare model-level latency, throughput, success rate and request volume over the selected time range.': '選択した期間内で、モデルごとのレイテンシ、スループット、成功率、リクエスト数を比較します。',
        'Select model': 'モデルを選択',
        'Selected model throughput': '選択中モデルのスループット',
        'Top models by request volume': 'リクエスト数上位のモデル',
        'No performance data available for the selected range.': '選択した期間に利用可能な性能データはありません。',
        'Group-level metrics for {{model}}': '{{model}} のグループ別メトリクス',
        'No group performance data available for the selected model.': '選択したモデルに利用可能なグループ別性能データはありません。',
        'Overall average latency': '全体平均レイテンシ',
        'Overall average success rate': '全体平均成功率',
        'Model SLO Analytics': 'モデル SLO 分析',
        'Filter by model name': 'モデル名で絞り込み',
        'P99 Latency': 'P99 レイテンシ',
        'P99 TTFT': 'P99 初字レイテンシ',
        'P99 TPOT': 'P99 TPOT',
        'P99 token output time': 'P99 トークン出力時間',
        'RPM': 'RPM',
        'TPM': 'TPM',
        'SLO': 'SLO',
        'No model SLO data available for the selected range.': '選択した期間に利用可能なモデル SLO データはありません。',
        'SLO TTFT threshold': 'SLO 初字レイテンシ閾値',
        'SLO TTFT ≤ {{ms}} ms': 'SLO 初字 ≤ {{ms}} ms',
        'SLO TPOT threshold': 'SLO TPOT 閾値',
        'SLO TPOT ≤ {{ms}} ms': 'SLO TPOT ≤ {{ms}} ms',
        'Sort by': '並び替え',
        'Model SLA Analytics': 'モデル SLA 分析',
        'SLA': 'SLA',
        'Total Windows': '総ウィンドウ数',
        'Error Windows': 'エラーウィンドウ数',
        'Total Requests': '総リクエスト数',
        'Failed Requests': '失敗リクエスト数',
        'No model SLA data available for the selected range.': '選択した期間に利用可能なモデル SLA データはありません。',
        'RPM/TPM Limits': 'RPM/TPM 制限',
        'Set per-minute request and token limits. More specific rules override less specific rules; 0 means unlimited.': '1 分あたりのリクエスト数とトークン数を制限します。より具体的なルールが優先され、0 は無制限です。',
        'Apply to': '適用対象',
        'Global default': 'グローバル既定値',
        'User group': 'ユーザーグループ',
        'User and model': 'ユーザーとモデル',
        'Target': '対象',
        'Every user': 'すべてのユーザー',
        'Select a user group': 'ユーザーグループを選択',
        'Select a user': 'ユーザーを選択',
        'Select a model': 'モデルを選択',
        'Add rate limit': 'レート制限を追加',
        'Add': '追加',
        'Rate limit saved': 'レート制限を保存しました',
        'No rate limits configured': 'レート制限は未設定です',
    },
    ru: {
        'MMseqs': 'MMseqs',
        'User SLA Analytics': 'SLA пользователей',
        'No user SLA data available for the selected range.': 'Нет данных SLA пользователей за выбранный период.',
        'Request Routing': 'Маршрутизация запросов',
        'JSON Configuration': 'Конфигурация JSON',
        'Model Performance Statistics': 'Статистика производительности моделей',
        'Compare model-level latency, throughput, success rate and request volume over the selected time range.': 'Сравнивайте задержку, пропускную способность, успешность и объём запросов по моделям за выбранный период.',
        'Select model': 'Выбрать модель',
        'Selected model throughput': 'Пропускная способность выбранной модели',
        'Top models by request volume': 'Популярные модели по числу запросов',
        'No performance data available for the selected range.': 'Для выбранного диапазона нет данных о производительности.',
        'Group-level metrics for {{model}}': 'Метрики по группам для {{model}}',
        'No group performance data available for the selected model.': 'Для выбранной модели нет данных о производительности по группам.',
        'Overall average latency': 'Общая средняя задержка',
        'Overall average success rate': 'Общий средний процент успеха',
        'Model SLO Analytics': 'Аналитика SLO моделей',
        'Filter by model name': 'Фильтр по имени модели',
        'P99 Latency': 'Задержка P99',
        'P99 TTFT': 'TTFT P99',
        'P99 TPOT': 'TPOT P99',
        'P99 token output time': 'P99 время вывода одного токена',
        'RPM': 'RPM',
        'TPM': 'TPM',
        'SLO': 'SLO',
        'No model SLO data available for the selected range.': 'Для выбранного диапазона нет данных SLO по моделям.',
        'SLO TTFT threshold': 'Порог TTFT SLO',
        'SLO TTFT ≤ {{ms}} ms': 'SLO TTFT ≤ {{ms}} мс',
        'SLO TPOT threshold': 'Порог TPOT SLO',
        'SLO TPOT ≤ {{ms}} ms': 'SLO TPOT ≤ {{ms}} мс',
        'Sort by': 'Сортировать по',
        'Model SLA Analytics': 'Аналитика SLA моделей',
        'SLA': 'SLA',
        'Total Windows': 'Всего окон',
        'Error Windows': 'Ошибочных окон',
        'Total Requests': 'Всего запросов',
        'Failed Requests': 'Неудачных запросов',
        'No model SLA data available for the selected range.': 'Для выбранного диапазона нет данных SLA по моделям.',
        'RPM/TPM Limits': 'Лимиты RPM/TPM',
        'Set per-minute request and token limits. More specific rules override less specific rules; 0 means unlimited.': 'Установите лимиты запросов и токенов в минуту. Более конкретные правила имеют приоритет; 0 означает отсутствие лимита.',
        'Apply to': 'Применить к',
        'Global default': 'Глобальное значение',
        'User group': 'Группа пользователей',
        'User and model': 'Пользователь и модель',
        'Target': 'Цель',
        'Every user': 'Все пользователи',
        'Select a user group': 'Выберите группу',
        'Select a user': 'Выберите пользователя',
        'Select a model': 'Выберите модель',
        'Add rate limit': 'Добавить лимит',
        'Add': 'Добавить',
        'Rate limit saved': 'Лимит сохранён',
        'No rate limits configured': 'Лимиты не настроены',
    },
    vi: {
        'MMseqs': 'MMseqs',
        'User SLA Analytics': 'Thống kê SLA người dùng',
        'No user SLA data available for the selected range.': 'Không có dữ liệu SLA người dùng trong khoảng thời gian đã chọn.',
        'Request Routing': 'Định tuyến yêu cầu',
        'JSON Configuration': 'Cấu hình JSON',
        'Model Performance Statistics': 'Thống kê hiệu năng mô hình',
        'Compare model-level latency, throughput, success rate and request volume over the selected time range.': 'So sánh độ trễ, thông lượng, tỷ lệ thành công và số lượng yêu cầu của từng mô hình trong khoảng thời gian đã chọn.',
        'Select model': 'Chọn mô hình',
        'Selected model throughput': 'Thông lượng của mô hình đã chọn',
        'Top models by request volume': 'Các mô hình hàng đầu theo số lượng yêu cầu',
        'No performance data available for the selected range.': 'Không có dữ liệu hiệu năng cho khoảng thời gian đã chọn.',
        'Group-level metrics for {{model}}': 'Chỉ số theo nhóm cho {{model}}',
        'No group performance data available for the selected model.': 'Không có dữ liệu hiệu năng theo nhóm cho mô hình đã chọn.',
        'Overall average latency': 'Độ trễ trung bình tổng thể',
        'Overall average success rate': 'Tỷ lệ thành công trung bình tổng thể',
        'Model SLO Analytics': 'Phân tích SLO mô hình',
        'Filter by model name': 'Lọc theo tên mô hình',
        'P99 Latency': 'Độ trễ P99',
        'P99 TTFT': 'TTFT P99',
        'P99 TPOT': 'TPOT P99',
        'P99 token output time': 'Thời gian xuất một token P99',
        'RPM': 'RPM',
        'TPM': 'TPM',
        'SLO': 'SLO',
        'No model SLO data available for the selected range.': 'Không có dữ liệu SLO mô hình cho khoảng thời gian đã chọn.',
        'SLO TTFT threshold': 'Ngưỡng TTFT SLO',
        'SLO TTFT ≤ {{ms}} ms': 'SLO TTFT ≤ {{ms}} ms',
        'SLO TPOT threshold': 'Ngưỡng TPOT SLO',
        'SLO TPOT ≤ {{ms}} ms': 'SLO TPOT ≤ {{ms}} ms',
        'Sort by': 'Sắp xếp theo',
        'Model SLA Analytics': 'Phân tích SLA mô hình',
        'SLA': 'SLA',
        'Total Windows': 'Tổng số cửa sổ',
        'Error Windows': 'Cửa sổ lỗi',
        'Total Requests': 'Tổng số yêu cầu',
        'Failed Requests': 'Yêu cầu thất bại',
        'No model SLA data available for the selected range.': 'Không có dữ liệu SLA mô hình cho khoảng thời gian đã chọn.',
        'RPM/TPM Limits': 'Giới hạn RPM/TPM',
        'Set per-minute request and token limits. More specific rules override less specific rules; 0 means unlimited.': 'Đặt giới hạn yêu cầu và token mỗi phút. Quy tắc cụ thể hơn sẽ được ưu tiên; 0 là không giới hạn.',
        'Apply to': 'Áp dụng cho',
        'Global default': 'Mặc định toàn cục',
        'User group': 'Nhóm người dùng',
        'User and model': 'Người dùng và mô hình',
        'Target': 'Đối tượng',
        'Every user': 'Mọi người dùng',
        'Select a user group': 'Chọn nhóm người dùng',
        'Select a user': 'Chọn người dùng',
        'Select a model': 'Chọn mô hình',
        'Add rate limit': 'Thêm giới hạn',
        'Add': 'Thêm',
        'Rate limit saved': 'Đã lưu giới hạn',
        'No rate limits configured': 'Chưa cấu hình giới hạn',
    },
}

const routingLabels = {
    'Selected channels do not support any selected model': ['Selected channels do not support any selected model', '已选渠道不支持任何所选模型，请重新选择', 'Les canaux sélectionnés ne prennent en charge aucun modèle sélectionné', '選択したチャネルは選択したモデルに対応していません', 'Выбранные каналы не поддерживают выбранные модели', 'Kênh đã chọn không hỗ trợ mô hình đã chọn'],
    'Rule Name': ['Rule Name', '规则名称', 'Nom de la règle', 'ルール名', 'Название правила', 'Tên quy tắc'],
    'Selected channels do not support all selected models': ['Selected channels do not support all selected models', '已选渠道不支持全部所选模型，请重新选择', 'Les canaux sélectionnés ne prennent pas en charge tous les modèles', '選択したチャネルはすべてのモデルに対応していません', 'Выбранные каналы поддерживают не все модели', 'Kênh đã chọn không hỗ trợ tất cả mô hình'],
    'Minimum Input Tokens (inclusive)': ['Minimum Input Tokens (inclusive)', '输入 token 下限（包含）', 'Minimum de tokens d’entrée (inclus)', '入力トークン下限（含む）', 'Минимум входных токенов (включительно)', 'Token đầu vào tối thiểu (bao gồm)'],
    'Maximum Input Tokens (exclusive)': ['Maximum Input Tokens (exclusive)', '输入 token 上限（不包含）', 'Maximum de tokens d’entrée (exclu)', '入力トークン上限（含まない）', 'Максимум входных токенов (не включительно)', 'Token đầu vào tối đa (không bao gồm)'],
    'Remove Range': ['Remove Range', '删除区间', 'Supprimer la plage', '範囲を削除', 'Удалить диапазон', 'Xóa khoảng'],
    'Add Token Range': ['Add Token Range', '添加 token 区间', 'Ajouter une plage de tokens', 'トークン範囲を追加', 'Добавить диапазон токенов', 'Thêm khoảng token'],
    'Add Instance': ['Add Instance', '添加实例', 'Ajouter une instance', 'インスタンスを追加', 'Добавить экземпляр', 'Thêm phiên bản'],
    'Remove Instance': ['Remove Instance', '删除实例', 'Supprimer l’instance', 'インスタンスを削除', 'Удалить экземпляр', 'Xóa phiên bản'],
    'No instances configured': ['No instances configured', '暂无实例', 'Aucune instance configurée', 'インスタンス未設定', 'Нет настроенных экземпляров', 'Chưa cấu hình phiên bản'],
    'Instance ID': ['Instance ID', '实例标识', 'Identifiant de l’instance', 'インスタンス ID', 'ID экземпляра', 'ID phiên bản'],
    'Maximum Inflight Requests': ['Maximum Inflight Requests', '最大并发请求数', 'Requêtes simultanées maximales', '最大同時リクエスト数', 'Максимум одновременных запросов', 'Số yêu cầu đồng thời tối đa'],
    'Work Capacity Units': ['Work Capacity Units', '负载容量单位', 'Unités de capacité de charge', '負荷容量単位', 'Единицы ёмкости нагрузки', 'Đơn vị khả năng tải'],
    'Rule ID': ['Rule ID', '规则标识', 'Identifiant de règle', 'ルール ID', 'ID правила', 'ID quy tắc'],
    'Remove Rule': ['Remove Rule', '删除规则', 'Supprimer la règle', 'ルールを削除', 'Удалить правило', 'Xóa quy tắc'],
    'Request Interfaces': ['Request Interfaces', '请求接口', 'Interfaces de requête', 'リクエスト API', 'Интерфейсы запросов', 'Giao diện yêu cầu'],
    'Long Request Threshold (tokens)': ['Long Request Threshold (tokens)', '长请求分界（token）', 'Seuil des requêtes longues (tokens)', '長いリクエストの閾値（トークン）', 'Порог длинных запросов (токены)', 'Ngưỡng yêu cầu dài (token)'],
    'Short Request Pool': ['Short Request Pool', '短请求实例池', 'Pool de requêtes courtes', '短いリクエストのプール', 'Пул коротких запросов', 'Nhóm yêu cầu ngắn'],
    'Long Request Pool': ['Long Request Pool', '长请求实例池', 'Pool de requêtes longues', '長いリクエストのプール', 'Пул длинных запросов', 'Nhóm yêu cầu dài'],
    'Input Work Weight': ['Input Work Weight', '输入负载权重', 'Poids de charge en entrée', '入力負荷の重み', 'Вес входной нагрузки', 'Trọng số tải đầu vào'],
    'Output Work Weight': ['Output Work Weight', '输出负载权重', 'Poids de charge en sortie', '出力負荷の重み', 'Вес выходной нагрузки', 'Trọng số tải đầu ra'],
    'Default Output Budget': ['Default Output Budget', '默认输出预算', 'Budget de sortie par défaut', '既定の出力予算', 'Бюджет вывода по умолчанию', 'Ngân sách đầu ra mặc định'],
    'Output Budget Cap': ['Output Budget Cap', '输出预算上限', 'Plafond du budget de sortie', '出力予算の上限', 'Предел бюджета вывода', 'Giới hạn ngân sách đầu ra'],
    'Invalid routing configuration': ['Invalid routing configuration', '路由配置格式或参数无效', 'Configuration de routage invalide', 'ルーティング設定が無効です', 'Недопустимая конфигурация маршрутизации', 'Cấu hình định tuyến không hợp lệ'],
    'Capacity State Backend': ['Capacity State Backend', '容量状态存储', 'Stockage de l’état de capacité', '容量状態の保存先', 'Хранилище состояния ёмкости', 'Lưu trữ trạng thái khả năng tải'],
    'Local (single gateway)': ['Local (single gateway)', '本地（单网关）', 'Local (passerelle unique)', 'ローカル（単一ゲートウェイ）', 'Локально (один шлюз)', 'Cục bộ (một cổng)'],
    'Failed to load channels': ['Failed to load channels', '渠道加载失败', 'Échec du chargement des canaux', 'チャネルの読み込みに失敗しました', 'Не удалось загрузить каналы', 'Không thể tải kênh'],
}
for (const [key, values] of Object.entries(routingLabels)) {
    for (const [index, locale] of ['en', 'zh', 'fr', 'ja', 'ru', 'vi'].entries()) {
        newKeys[locale][key] = values[index]
    }
}

const catalogLabels = {
    'Describe this model... Supports Markdown.': ['Describe this model... Supports Markdown.', '描述此模型... 支持 Markdown。', 'Décrivez ce modèle... Markdown pris en charge.', 'このモデルを説明... Markdown 対応。', 'Опишите модель... Поддерживается Markdown.', 'Mô tả mô hình... Hỗ trợ Markdown.', '描述此模型... 支援 Markdown。'],
    'Max input': ['Max input', '最大输入', 'Entrée maximale', '最大入力', 'Максимальный ввод', 'Đầu vào tối đa', '最大輸入'],
    'Context window': ['Context window', '上下文窗口', 'Fenêtre de contexte', 'コンテキストウィンドウ', 'Контекстное окно', 'Cửa sổ ngữ cảnh', '上下文視窗'],
    'Model rate limits': ['Model rate limits', '模型限流', 'Limites du modèle', 'モデルのレート制限', 'Лимиты модели', 'Giới hạn mô hình', '模型限流'],
    'Show actual rate limits': ['Show actual rate limits', '显示实际配置', 'Afficher les limites effectives', '実際の制限を表示', 'Показать действующие лимиты', 'Hiển thị giới hạn thực tế', '顯示實際設定'],
    'Sign in to view actual rate limits': ['Sign in to view actual rate limits', '登录后查看实际限流配置', 'Connectez-vous pour voir vos limites effectives', 'ログインして実際の制限を確認', 'Войдите, чтобы увидеть действующие лимиты', 'Đăng nhập để xem giới hạn thực tế', '登入後查看實際限流設定'],
    'Failed to load rate limits': ['Failed to load rate limits', '限流配置加载失败', 'Échec du chargement des limites', 'レート制限の読み込みに失敗しました', 'Не удалось загрузить лимиты', 'Không thể tải giới hạn', '限流設定載入失敗'],
}
for (const [key, values] of Object.entries(catalogLabels)) {
    for (const [index, locale] of ['en', 'zh', 'fr', 'ja', 'ru', 'vi', 'zh-TW'].entries()) {
        newKeys[locale][key] = values[index]
    }
}
const filingLabels = {
    'Model filing': ['Model filing', '模型备案', 'Enregistrement du modèle', 'モデル届出', 'Регистрация модели', 'Đăng ký mô hình', '模型備案'],
    'Filing jurisdiction': ['Filing jurisdiction', '属地', 'Juridiction', '管轄地域', 'Юрисдикция', 'Địa bàn', '屬地'],
    'Filed model name': ['Filed model name', '模型名称', 'Nom du modèle enregistré', '届出モデル名', 'Зарегистрированное имя модели', 'Tên mô hình đăng ký', '模型名稱'],
    'Filing organization': ['Filing organization', '备案单位', 'Organisme déclarant', '届出組織', 'Регистрирующая организация', 'Đơn vị đăng ký', '備案單位'],
    'Filing number': ['Filing number', '备案号', 'Numéro d’enregistrement', '届出番号', 'Регистрационный номер', 'Số đăng ký', '備案號'],
    'Filing date': ['Filing date', '备案时间', 'Date d’enregistrement', '届出日', 'Дата регистрации', 'Ngày đăng ký', '備案時間'],
}
for (const [key, values] of Object.entries(filingLabels)) {
    for (const [index, locale] of ['en', 'zh', 'fr', 'ja', 'ru', 'vi', 'zh-TW'].entries()) {
        newKeys[locale][key] = values[index]
    }
}
const rateLimitScopeLabels = {
    'User group and model': ['User group and model', '用户组与模型', 'Groupe d’utilisateurs et modèle', 'ユーザーグループとモデル', 'Группа пользователей и модель', 'Nhóm người dùng và mô hình', '使用者群組與模型'],
}
for (const [key, values] of Object.entries(rateLimitScopeLabels)) {
    for (const [index, locale] of ['en', 'zh', 'fr', 'ja', 'ru', 'vi', 'zh-TW'].entries()) {
        newKeys[locale][key] = values[index]
    }
}
let selectedKeys = process.argv.includes('--model-catalog') ? new Set(Object.keys(catalogLabels)) : null
if (process.argv.includes('--minimax-video-v2')) {
    const key = 'MiniMax Video V2 (/v2/video_generation)'
    const labels = { en: key, zh: 'MiniMax 视频 V2', 'zh-TW': 'MiniMax 影片 V2', fr: 'MiniMax Vidéo V2', ja: 'MiniMax 動画 V2', ru: 'MiniMax Видео V2', vi: 'MiniMax Video V2' }
    for (const [locale, label] of Object.entries(labels)) {
        newKeys[locale][key] = locale === 'en' ? label : `${label} (/v2/video_generation)`
    }
    selectedKeys = new Set([key])
}
if (process.argv.includes('--generation-labels')) {
    newKeys.zh['Image Generation'] = '图像生成'
    selectedKeys = new Set(['Image Generation'])
}
if (process.argv.includes('--video-generation-modes')) {
    const labels = {
        'Generation mode': ['Generation mode', '生成模式', 'Mode de génération', '生成モード', 'Режим генерации', 'Chế độ tạo', '生成模式'],
        'Omni reference': ['Omni reference', '全能参考', 'Références multimodales', 'マルチモーダル参照', 'Мультимодальные референсы', 'Tham chiếu đa phương thức', '全能參考'],
        'First and last frames': ['First and last frames', '首尾帧', 'Première et dernière images', '最初と最後のフレーム', 'Первый и последний кадры', 'Khung hình đầu và cuối', '首尾影格'],
        'First frame': ['First frame', '首帧', 'Première image', '最初のフレーム', 'Первый кадр', 'Khung hình đầu', '首影格'],
        'Last frame': ['Last frame', '尾帧', 'Dernière image', '最後のフレーム', 'Последний кадр', 'Khung hình cuối', '尾影格'],
        'Swap frames': ['Swap frames', '交换首尾帧', 'Permuter les images', 'フレームを入れ替える', 'Поменять кадры местами', 'Đổi chỗ hai khung hình', '交換首尾影格'],
        'Video editing': ['Video editing', '视频编辑', 'Montage vidéo', '動画編集', 'Редактирование видео', 'Chỉnh sửa video', '影片編輯'],
        'Video extension': ['Video extension', '视频延长', 'Prolongation vidéo', '動画延長', 'Продление видео', 'Kéo dài video', '影片延長'],
    }
    const locales = ['en', 'zh', 'fr', 'ja', 'ru', 'vi', 'zh-TW']
    for (const [key, values] of Object.entries(labels)) {
        for (const [index, locale] of locales.entries()) newKeys[locale][key] = values[index]
    }
    selectedKeys = new Set(Object.keys(labels))
}
if (process.argv.includes('--video-reference-image')) {
    const labels = {
    'Temporary download URL': ['Temporary download URL', '临时下载链接', 'Lien de téléchargement temporaire', '一時ダウンロードURL', 'Временная ссылка для скачивания', 'Liên kết tải xuống tạm thời', '臨時下載連結'],
    'Set API_KEY to one of your existing gateway API keys.': ['Set API_KEY to one of your existing gateway <keysLink>API keys</keysLink>.', '将 API_KEY 设为你已有的网关 <keysLink>API 密钥</keysLink>。', 'Définissez API_KEY sur une de vos <keysLink>clés API</keysLink> de la passerelle.', 'API_KEY に既存のゲートウェイ <keysLink>API キー</keysLink>を設定してください。', 'Укажите в API_KEY один из своих <keysLink>ключей API</keysLink> шлюза.', 'Đặt API_KEY thành một <keysLink>khóa API</keysLink> cổng hiện có của bạn.', '將 API_KEY 設為你現有的閘道 <keysLink>API 金鑰</keysLink>。'],
    'File upload failed': ['File upload failed', '文件上传失败', 'Échec de l’envoi du fichier', 'ファイルのアップロードに失敗しました', 'Не удалось загрузить файл', 'Tải tệp lên thất bại', '檔案上傳失敗'],
        'Video Generation': ['Video Generation', '视频生成', 'Génération de vidéos', '動画生成', 'Генерация видео', 'Tạo video', '影片生成'],
        'Reference image': ['Reference image', '参考图', 'Image de référence', '参照画像', 'Исходное изображение', 'Ảnh tham chiếu', '參考圖片'],
        'Reference media': ['Reference media', '参考素材', 'Médias de référence', '参照素材', 'Референсы', 'Tư liệu tham chiếu', '參考素材'],
        'Reference file format or size is not supported': ['Reference file format or size is not supported', '不支持此参考文件的格式或大小', 'Format ou taille du fichier de référence non pris en charge', '参照ファイルの形式またはサイズに対応していません', 'Формат или размер файла не поддерживается', 'Định dạng hoặc kích thước tệp không được hỗ trợ', '不支援此參考檔案的格式或大小'],
        'Up to 3 reference videos and 3 reference audio files': ['Up to 3 reference videos and 3 reference audio files', '参考视频和参考音频各最多 3 个', '3 vidéos et 3 fichiers audio de référence au maximum', '参照動画と参照音声はそれぞれ3件まで', 'До 3 видео и 3 аудиофайлов', 'Tối đa 3 video và 3 tệp âm thanh tham chiếu', '參考影片和參考音訊各最多 3 個'],
        'Reference file upload failed': ['Reference file upload failed', '参考文件上传失败', 'Échec de l’envoi du fichier de référence', '参照ファイルのアップロードに失敗しました', 'Не удалось загрузить файл', 'Không thể tải lên tệp tham chiếu', '參考檔案上傳失敗'],
        'This model only accepts reference images': ['This model only accepts reference images', '此模型仅接受参考图', 'Ce modèle accepte uniquement des images de référence', 'このモデルは参照画像のみ対応しています', 'Модель принимает только изображения', 'Mô hình này chỉ nhận ảnh tham chiếu', '此模型僅接受參考圖片'],
        'Reference image limit: {{limit}}': ['Reference image limit: {{limit}}', '参考图上限：{{limit}} 张', 'Limite d’images de référence : {{limit}}', '参照画像の上限：{{limit}}枚', 'Лимит изображений: {{limit}}', 'Giới hạn ảnh tham chiếu: {{limit}}', '參考圖片上限：{{limit}} 張'],
        'Image upload failed': ['Image upload failed', '图片上传失败', 'Échec de l’envoi de l’image', '画像のアップロードに失敗しました', 'Не удалось загрузить изображение', 'Tải ảnh lên thất bại', '圖片上傳失敗'],
        'Choose a JPEG, PNG or WebP image up to 10 MB': ['Choose a JPEG, PNG or WebP image up to 10 MB', '请选择不超过 10 MB 的 JPEG、PNG 或 WebP 图片', 'Choisissez une image JPEG, PNG ou WebP de 10 Mo maximum', '10 MB 以下の JPEG、PNG、WebP 画像を選択してください', 'Выберите изображение JPEG, PNG или WebP размером до 10 МБ', 'Chọn ảnh JPEG, PNG hoặc WebP tối đa 10 MB', '請選擇不超過 10 MB 的 JPEG、PNG 或 WebP 圖片'],
        'Aspect Ratio': ['Aspect Ratio', '宽高比', 'Format d’image', 'アスペクト比', 'Соотношение сторон', 'Tỷ lệ khung hình', '長寬比'],
    }
    const locales = ['en', 'zh', 'fr', 'ja', 'ru', 'vi', 'zh-TW']
    for (const [key, values] of Object.entries(labels)) {
        for (const [index, locale] of locales.entries()) newKeys[locale][key] = values[index]
    }
    selectedKeys = new Set(Object.keys(labels))
}
if (process.argv.includes('--model-filing')) {
    selectedKeys = new Set(Object.keys(filingLabels))
}
if (process.argv.includes('--rate-limit-scopes')) {
    selectedKeys = new Set(Object.keys(rateLimitScopeLabels))
}

const groupTokenRatioLabels = {
    en: {
        'Input coefficient': 'Input coefficient',
        'Output coefficient': 'Output coefficient',
        'Expected a JSON object of non-negative group coefficients': 'Expected a JSON object of non-negative group coefficients',
    },
    zh: {
        'Input coefficient': '输入系数',
        'Output coefficient': '输出系数',
        'Expected a JSON object of non-negative group coefficients': '请输入分组到非负系数的 JSON 对象',
    },
    'zh-TW': {
        'Input coefficient': '輸入係數',
        'Output coefficient': '輸出係數',
        'Expected a JSON object of non-negative group coefficients': '請輸入分組到非負係數的 JSON 物件',
    },
    fr: {
        'Input coefficient': 'Coefficient d’entrée',
        'Output coefficient': 'Coefficient de sortie',
        'Expected a JSON object of non-negative group coefficients': 'Un objet JSON associant les groupes à des coefficients non négatifs est requis',
    },
    ja: {
        'Input coefficient': '入力係数',
        'Output coefficient': '出力係数',
        'Expected a JSON object of non-negative group coefficients': 'グループと非負の係数を対応付けた JSON オブジェクトを入力してください',
    },
    ru: {
        'Input coefficient': 'Коэффициент ввода',
        'Output coefficient': 'Коэффициент вывода',
        'Expected a JSON object of non-negative group coefficients': 'Ожидается JSON-объект с группами и неотрицательными коэффициентами',
    },
    vi: {
        'Input coefficient': 'Hệ số đầu vào',
        'Output coefficient': 'Hệ số đầu ra',
        'Expected a JSON object of non-negative group coefficients': 'Cần một đối tượng JSON ánh xạ nhóm tới hệ số không âm',
    },
}
if (process.argv.includes('--service-pricing')) {
    const labels = {
        'Service Pricing': ['Service Pricing', '服务定价', 'Tarifs des services', 'サービス料金', 'Тарифы на услуги', 'Giá dịch vụ', '服務定價'],
        'Daily free queries per user': ['Daily free queries per user', '每位用户每日免费查询次数', 'Requêtes gratuites par utilisateur et par jour', 'ユーザーごとの1日あたり無料クエリ数', 'Бесплатных запросов на пользователя в день', 'Lượt truy vấn miễn phí mỗi người dùng mỗi ngày', '每位使用者每日免費查詢次數'],
        'Per-character': ['Per-character', '按字符', 'Par caractère', '文字単位', 'За символ', 'Theo ký tự', '按字元'],
        'Per-residue': ['Per-residue', '按残基', 'Par résidu', '残基単位', 'За остаток', 'Theo gốc axit amin', '按殘基'],
        'USD per 100 residues': ['USD per 100 residues', '美元 / 100 残基', 'USD pour 100 résidus', '100残基あたりのUSD', 'USD за 100 остатков', 'USD mỗi 100 gốc axit amin', '美元 / 100 殘基'],
        'Input Characters': ['Input Characters', '输入字符数', 'Caractères saisis', '入力文字数', 'Входные символы', 'Số ký tự đầu vào', '輸入字元數'],
        'USD per 100 characters': ['USD per 100 characters', '美元 / 100 字符', 'USD pour 100 caractères', '100文字あたりのUSD', 'USD за 100 символов', 'USD mỗi 100 ký tự', '美元 / 100 字元'],
    }
    const locales = ['en', 'zh', 'fr', 'ja', 'ru', 'vi', 'zh-TW']
    for (const [key, values] of Object.entries(labels)) {
        for (const [index, locale] of locales.entries()) newKeys[locale][key] = values[index]
    }
    selectedKeys = new Set(Object.keys(labels))
}
if (process.argv.includes('--group-token-ratios')) {
    for (const [locale, labels] of Object.entries(groupTokenRatioLabels)) {
        Object.assign(newKeys[locale], labels)
    }
    selectedKeys = new Set(Object.keys(groupTokenRatioLabels.en))
}

if (process.argv.includes('--pdf-page-tiers')) {
    const keys = ['Header name', 'Request headers (JSON)', 'PDF page price', 'PDF pages', 'USD per PDF page', 'CNY per PDF page', 'Duplicate PDF page count header', 'PDF page count must be an integer between 0 and 10000']
    const labels = {
        en: keys,
        zh: ['请求头名称', '请求头（JSON）', 'PDF 每页单价', 'PDF 页数', '美元/PDF 页', '人民币/PDF 页', 'PDF 页数请求头重复', 'PDF 页数必须为 0 到 10000 的整数'],
        'zh-TW': ['請求標頭名稱', '請求標頭（JSON）', 'PDF 每頁單價', 'PDF 頁數', '美元/PDF 頁', '人民幣/PDF 頁', 'PDF 頁數請求標頭重複', 'PDF 頁數必須為 0 到 10000 的整數'],
        fr: ['Nom de l’en-tête', 'En-têtes de requête (JSON)', 'Prix par page PDF', 'Pages PDF', 'USD par page PDF', 'CNY par page PDF', 'En-tête de nombre de pages PDF dupliqué', 'Le nombre de pages PDF doit être un entier entre 0 et 10000'],
        ja: ['ヘッダー名', 'リクエストヘッダー（JSON）', 'PDF ページ単価', 'PDF ページ数', 'USD/PDF ページ', 'CNY/PDF ページ', 'PDF ページ数ヘッダーが重複しています', 'PDF ページ数は 0 から 10000 の整数で指定してください'],
        ru: ['Имя заголовка', 'Заголовки запроса (JSON)', 'Цена за страницу PDF', 'Страницы PDF', 'USD за страницу PDF', 'CNY за страницу PDF', 'Заголовок числа страниц PDF повторяется', 'Число страниц PDF должно быть целым от 0 до 10000'],
        vi: ['Tên tiêu đề', 'Tiêu đề yêu cầu (JSON)', 'Đơn giá mỗi trang PDF', 'Số trang PDF', 'USD mỗi trang PDF', 'CNY mỗi trang PDF', 'Tiêu đề số trang PDF bị trùng', 'Số trang PDF phải là số nguyên từ 0 đến 10000'],
    }
    for (const [locale, values] of Object.entries(labels)) {
        Object.assign(newKeys[locale], Object.fromEntries(keys.map((key, index) => [key, values[index]])))
    }
    selectedKeys = new Set(keys)
}

if (process.argv.includes('--h3-extra')) {
    const keys = ['Flow Shift', 'Context IR', 'LoRA']
    const labels = {
        en: keys,
        zh: ['流偏移', '提示词增强', 'LoRA'],
        'zh-TW': ['流偏移', '提示詞增強', 'LoRA'],
        fr: ['Décalage du flux', 'IR contextuel', 'LoRA'],
        ja: ['フローシフト', 'コンテキスト IR', 'LoRA'],
        ru: ['Сдвиг потока', 'Контекстный IR', 'LoRA'],
        vi: ['Độ dịch luồng', 'IR ngữ cảnh', 'LoRA'],
    }
    for (const [locale, values] of Object.entries(labels)) {
        Object.assign(newKeys[locale], Object.fromEntries(keys.map((key, index) => [key, values[index]])))
    }
    selectedKeys = new Set(keys)
}

if (process.argv.includes('--mmseqs-pricing')) {
    const keys = ['Billing scope', 'Total residues across all queries', 'Residues per query', 'Residue upper limit', 'Enter increasing residue limits and non-negative prices.']
    const labels = {
        en: keys,
        zh: ['计费范围', '所有 q 的残基总数', '每个 q 的残基数', '残基数上限', '请按从小到大的顺序填写残基数上限，单价不能为负数。'],
        'zh-TW': ['計費範圍', '所有 q 的殘基總數', '每個 q 的殘基數', '殘基數上限', '請依由小到大的順序輸入殘基數上限，單價不得為負數。'],
        fr: ['Périmètre de facturation', 'Total des résidus de toutes les requêtes', 'Résidus par requête', 'Nombre maximal de résidus', 'Saisissez des seuils croissants et des prix positifs ou nuls.'],
        ja: ['課金範囲', '全クエリの残基数合計', 'クエリごとの残基数', '残基数の上限', '残基数の上限を昇順で入力し、単価は 0 以上にしてください。'],
        ru: ['Область тарификации', 'Общее число остатков по всем запросам', 'Число остатков на запрос', 'Верхний предел числа остатков', 'Укажите возрастающие пределы числа остатков и неотрицательные цены.'],
        vi: ['Phạm vi tính phí', 'Tổng số gốc axit amin của mọi truy vấn', 'Số gốc axit amin mỗi truy vấn', 'Giới hạn số gốc axit amin', 'Nhập các giới hạn tăng dần và đơn giá không âm.'],
    }
    for (const [locale, values] of Object.entries(labels)) {
        Object.assign(newKeys[locale], Object.fromEntries(keys.map((key, index) => [key, values[index]])))
    }
    selectedKeys = new Set(keys)
}

async function main() {
    let totalAdded = 0

    for (const [locale, trans] of Object.entries(newKeys)) {
        const filePath = path.join(LOCALES_DIR, `${locale}.json`)
        const json = JSON.parse(await fs.readFile(filePath, 'utf8'))

        let count = 0
        for (const [key, value] of Object.entries(trans)) {
            if (selectedKeys && !selectedKeys.has(key)) continue
            if (!Object.prototype.hasOwnProperty.call(json.translation, key)) {
                json.translation[key] = value
                count++
            } else if (json.translation[key] !== value) {
                json.translation[key] = value
                count++
            }
        }

        if (count > 0) {
            if (!process.argv.includes('--group-token-ratios') && !process.argv.includes('--h3-extra') && !process.argv.includes('--mmseqs-pricing')) {
                json.translation = Object.fromEntries(
                    Object.entries(json.translation).sort(([a], [b]) => a.localeCompare(b))
                )
            }
            await fs.writeFile(filePath, stableStringify(json), 'utf8')
        }

        console.log(`${locale}: ${count} translations applied`)
        totalAdded += count
    }

    console.log(`\nTotal: ${totalAdded} translations applied`)
}

main().catch((err) => {
    console.error(err)
    process.exitCode = 1
})
