# FoxxyCode как модель в VS Code Copilot

VS Code Copilot подключает любой OpenAI-совместимый эндпоинт как чат-модель через `chatLanguageModels.json` (Manage Models, затем custom endpoint). Если направить его на работающий `foxxycode serve`, модели foxxycode и агент foxxycode появятся в выборе моделей Copilot Chat. Copilot читает строгий поток, описанный в разделе [Два диалекта потока](../reference/http-api.md#два-диалекта-потока); id моделей - те, что перечисляет `GET /v1/models` ([HTTP API](../reference/http-api.md)).

1. **Запустите сервер на адресе, доступном VS Code.** По умолчанию сервер слушает loopback на порту 12345, и этого хватает для VS Code на той же машине. Для VS Code на другой машине привяжите и защитите сервер так, как в рецепте [Сервер, которым управляют с ноутбука](server-driven-from-a-laptop.md), и передайте токен в VS Code как `apiKey`.

   ```bash
   foxxycode serve
   curl -s http://127.0.0.1:12345/v1/models | jq -r '.data[].id'   # the ids step 2 takes
   ```

2. **Зарегистрируйте эндпоинт.** По одной записи на каждый id модели. Id из `models[].model` означает, что foxxycode стоит на месте провайдера. Собственные инструменты Copilot предлагаются модели, а её вызовы возвращаются в Copilot, который выполняет их в редакторе, поэтому режим Agent в VS Code работает так же, как с провайдером напрямую. Включите `toolCalling`, а `vision` - когда у записи в `config.yaml` задано `multimodal: true`, потому что именно это пропускает картинки. Id `agent` - ReAct-агент foxxycode в роли модели. Он читает и правит своими инструментами рабочую папку, в которой запущен `foxxycode serve`, игнорирует инструменты, которые предлагает Copilot, а Copilot видит только ответ, поэтому оставьте у этой записи `toolCalling` выключенным и пользуйтесь ею из режима Ask в VS Code.

   ```json
   {
     "name": "FoxxyCode",
     "vendor": "customendpoint",
     "apiKey": "foxxycode",
     "apiType": "chat-completions",
     "models": [
       {
         "id": "neuraldeep/qwen3.8-27b",
         "name": "FoxxyCode · Qwen 3.8 27B",
         "url": "http://127.0.0.1:12345/v1/chat/completions",
         "toolCalling": true,
         "vision": true,
         "maxInputTokens": 128000,
         "maxOutputTokens": 8192
       },
       {
         "id": "agent",
         "name": "FoxxyCode · agent",
         "url": "http://127.0.0.1:12345/v1/chat/completions",
         "toolCalling": false,
         "maxInputTokens": 128000,
         "maxOutputTokens": 8192
       }
     ]
   }
   ```

   Copilot отправляет с каждым запросом свою `temperature`, и модель, вызванная напрямую, использует её вместо настроенной. Модель с рассуждением может её отклонить. Модель `codex` отклоняет всегда, как и модель `anthropic` с включённым extended thinking (включая `reasoning_default`) для любого значения кроме `1`; FoxxyCode отвечает `400` обеим до вызова провайдера. Модели OpenAI с рассуждением тоже отклоняют значение Copilot, а Qwen3 thinking на vLLM его принимает. Добавьте в запись каждой модели с рассуждением `"thinking": true` (это модель `codex` или та, чья строка в `GET /v1/models` содержит `reasoning_levels`), и Copilot перестанет отправлять `temperature`, как для любой модели с рассуждением.

   Bearer-аутентификация по умолчанию выключена, и форма VS Code примет любую строку в `apiKey`; если задан `httpserver.auth_token`, в `apiKey` нужен этот токен. Copilot отправляет весь диалог с каждым запросом, поэтому каждый запрос становится на сервере отдельной сессией, если только запись `requestHeaders` у модели не задаёт `X-FoxxyCode-Session-ID` с фиксированным id `sess_<hex>`, - тогда ходы попадают в один транскрипт.

3. **Помните о проверке разрешений у агента.** Модель `agent` выполняет инструменты в режиме разрешений своей сессии, а на запрос разрешения из Copilot ответить нельзя - ход ждёт ответа, который никогда не придёт. Новая сессия начинает в режиме, выбранном на сервере последним, поэтому, если доверяете агенту эту рабочую папку, выберите там `bypass` один раз - командой `/permissions bypass` в любой сессии этого сервера, из веб-интерфейса или консоли, - или запишите файл в `FOXXYCODE_HOME` сервера (по умолчанию `~/.foxxycode`) до его запуска. Иначе оставьте `ask` и отвечайте на запросы в веб-интерфейсе, где ход идёт вживую в своей сессии.

   ```bash
   echo '{"permissionMode": "bypass"}' > ~/.foxxycode/permission-mode.json
   ```

4. **Проверьте, что всё работает.** Выберите "FoxxyCode · Qwen 3.8 27B" в Copilot Chat и спросите что угодно - ответ придёт потоком, а у модели с рассуждением рассуждения покажутся в собственном раскрывающемся блоке Copilot, потому что Copilot читает поле `reasoning_content`. Тот же запрос из терминала показывает поток, который получил Copilot, - один choice, завершённый `stop` перед `[DONE]`.

   ```bash
   curl -sN http://127.0.0.1:12345/v1/chat/completions -H 'Content-Type: application/json' \
     -d '{"model":"neuraldeep/qwen3.8-27b","messages":[{"role":"user","content":"hello"}],"stream":true}' | tail -4
   ```

   Сообщение "Response contained no choices." в Copilot значит, что сервер не завершил choice. Проверьте, что `foxxycode serve` имеет версию, которая передаёт в потоке `finish_reason` (`foxxycode -v`, новее 0.2.84), и что ничто между ними не переписывает поток.

<!-- docsgen:source sha256=b4c4e290544bd243 -->
