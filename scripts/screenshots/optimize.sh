route-switch template register --config demo.yaml --template-id ticket-summary --name "Ticket summary" --prompt-text "Summarise the ticket from {customer_name} about {issue} in one sentence." --variables customer_name,issue --default-model gpt-4 --default-provider mock
route-switch --config demo.yaml --template-id ticket-summary --optimize-prompt
