package v1

import (
	"net/http"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
)

// Currency describe una moneda ISO 4217.
type Currency struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Symbol   string `json:"symbol"`
	Decimals int    `json:"decimals"`
}

// currencies es la lista pública de monedas admitidas en la interfaz. El
// backend acepta cualquier código de tres letras; esta lista solo alimenta
// el selector.
var currencies = []Currency{
	{"AED", "UAE Dirham", "د.إ", 2}, {"ARS", "Argentine Peso", "$", 2}, {"AUD", "Australian Dollar", "A$", 2},
	{"BGN", "Bulgarian Lev", "лв", 2}, {"BRL", "Brazilian Real", "R$", 2}, {"CAD", "Canadian Dollar", "C$", 2},
	{"CHF", "Swiss Franc", "CHF", 2}, {"CLP", "Chilean Peso", "$", 0}, {"CNY", "Chinese Yuan", "¥", 2},
	{"COP", "Colombian Peso", "$", 2}, {"CZK", "Czech Koruna", "Kč", 2}, {"DKK", "Danish Krone", "kr", 2},
	{"EGP", "Egyptian Pound", "E£", 2}, {"EUR", "Euro", "€", 2}, {"GBP", "Pound Sterling", "£", 2},
	{"HKD", "Hong Kong Dollar", "HK$", 2}, {"HUF", "Hungarian Forint", "Ft", 2}, {"IDR", "Indonesian Rupiah", "Rp", 2},
	{"ILS", "Israeli New Shekel", "₪", 2}, {"INR", "Indian Rupee", "₹", 2}, {"ISK", "Icelandic Króna", "kr", 0},
	{"JPY", "Japanese Yen", "¥", 0}, {"KRW", "South Korean Won", "₩", 0}, {"MAD", "Moroccan Dirham", "د.م.", 2},
	{"MXN", "Mexican Peso", "$", 2}, {"MYR", "Malaysian Ringgit", "RM", 2}, {"NOK", "Norwegian Krone", "kr", 2},
	{"NZD", "New Zealand Dollar", "NZ$", 2}, {"PEN", "Peruvian Sol", "S/", 2}, {"PHP", "Philippine Peso", "₱", 2},
	{"PLN", "Polish Złoty", "zł", 2}, {"RON", "Romanian Leu", "lei", 2}, {"RUB", "Russian Ruble", "₽", 2},
	{"SAR", "Saudi Riyal", "﷼", 2}, {"SEK", "Swedish Krona", "kr", 2}, {"SGD", "Singapore Dollar", "S$", 2},
	{"THB", "Thai Baht", "฿", 2}, {"TRY", "Turkish Lira", "₺", 2}, {"TWD", "New Taiwan Dollar", "NT$", 2},
	{"UAH", "Ukrainian Hryvnia", "₴", 2}, {"USD", "US Dollar", "$", 2}, {"UYU", "Uruguayan Peso", "$U", 2},
	{"VND", "Vietnamese Đồng", "₫", 0}, {"ZAR", "South African Rand", "R", 2},
}

// HandleCurrencies godoc
//
//	@Summary	Monedas ISO 4217
//	@Tags		Base
//	@Produce	json
//	@Success	200	{array}	Currency
//	@Router		/v1/currencies [get]
func (c *Controller) HandleCurrencies(w http.ResponseWriter, _ *http.Request) error {
	w.Header().Set("Cache-Control", "public, max-age=600")
	web.JSON(w, http.StatusOK, currencies)
	return nil
}
