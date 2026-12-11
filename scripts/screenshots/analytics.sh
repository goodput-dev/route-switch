curl -s localhost:29080/v1/system/analytics | jq .
curl -s localhost:29080/status | jq -c '.combinations[] | {id, model, requests: .analytics.total_requests, success_rate: .analytics.success_rate, avg_latency_ms: .analytics.avg_latency_ms}'
curl -s localhost:29080/v1/prompts/support-reply/stats | jq .
