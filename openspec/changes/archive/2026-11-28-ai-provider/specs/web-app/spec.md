## ADDED Requirements

### Requirement: AI disclosure page
`www` SHALL serve at `/legal/ai` a public page "AI on this instance", linked from every page's footer, built from the instance's `ai` block. Without a configured provider it SHALL state that nothing is sent to a language model. Otherwise it SHALL name the provider and the models per task, or state that the model runs on the instance's own infrastructure when `local` is true; state per enabled feature what is sent, that nothing is executed, and the retention implied by the data policy; state what the instance stores and that prompts are not stored; and link the instance's privacy page when one is set.

#### Scenario: Off
- **WHEN** a visitor opens `/legal/ai` on an instance whose `ai.reviews` and `ai.kataChecks` are `off`
- **THEN** the page states that no AI provider is configured and nothing is sent to a language model

#### Scenario: OpenRouter with zero retention
- **WHEN** `ai` names provider `OpenRouter`, review model `anthropic/claude-sonnet-5.5`, reviews `on_request` and data policy `zdr`
- **THEN** the page names OpenRouter and the model, says that a submission's files and the kata's text are sent for platform reviews, and that the provider keeps no copy after answering

#### Scenario: Footer link
- **WHEN** a visitor opens `/katas`
- **THEN** the footer links "AI on this instance" to `/legal/ai`
