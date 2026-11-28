## MODIFIED Requirements

### Requirement: Device approval page
`/device` SHALL be a signed-in page where the user enters a user code, or arrives with it in the `user_code` query parameter and has it looked up immediately, and then sees the code prominently with the request to compare it with the terminal, the client, the signed-in handle, the scope descriptions, the resource and when the request was made, a warning to approve only a request they just started themselves, and, as the last row of its card, Deny as a secondary button on the left and Approve as the primary button on the right, as on the consent page. It SHALL show the outcome of the decision and remove the code from the address, SHALL present expired, already decided, unknown and rate-limited codes with their own messages, and SHALL NOT offer the decision when it is displayed inside a frame.

#### Scenario: Prefilled code
- **WHEN** signed-in `bob` opens `/device?user_code=WDJB-MJHT`
- **THEN** the page requests `GET /api/v1/auth/device/WDJB-MJHT` and shows `WDJB-MJHT`, `Katalog CLI`, `@bob` and the request time with Approve and Deny

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/device?user_code=WDJB-MJHT`
- **THEN** they are sent to `/signin?returnTo=%2Fdevice%3Fuser_code%3DWDJB-MJHT`

#### Scenario: Approve
- **WHEN** `bob` approves
- **THEN** the page posts to `/api/v1/auth/device/WDJB-MJHT/approve` and states that the terminal is logged in

#### Scenario: Expired code
- **WHEN** the lookup answers 410 with code `expired_user_code`
- **THEN** the page says the code has expired and to run the command again

#### Scenario: Framed
- **WHEN** the page is loaded inside a frame
- **THEN** it shows no Approve control and asks to open the page directly
