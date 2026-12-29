package domain

type Asset struct {
	Code              string `json:"code"`
	Network           string `json:"network"`
	DisplayName       string `json:"display_name"`
	Decimals          int    `json:"decimals"`
	MinConfirmations  int    `json:"min_confirmations"`
	Native            bool   `json:"native"`
	ContractAddress   string `json:"contract_address,omitempty"`
	Enabled           bool   `json:"enabled"`
}

func (a Asset) Key() string {
	return a.Code + ":" + a.Network
}
