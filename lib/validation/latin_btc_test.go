package validation_test

import "testing"

func TestLatinAndBTCAddress(t *testing.T) {
	runValueCases(t, "latin", []valueCase{
		{"Hello", false},
		{"Cafeé", false},
		{"Žöß", false},
		{"Привет", true}, // Cyrillic
		{"سلام", true},   // Arabic
		{"你好", true},     // CJK
		{"Helloп", true},
	})
	runValueCases(t, "btc_address", []valueCase{
		{"1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa", false},
		{"3J98t1WpEZ73CNmQviecrnyiWrnqRhWNLy", false},
		{"bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq", false},
		{"bc1p5d7rjq7g6rdk2yhzks9smlaqtedr4dekq08ge8ztwac72sfr9rusxg3297", false},
		{"1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfN0", true},         // '0' not base58
		{"1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNO", true},         // 'O'
		{"1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNI", true},         // 'I'
		{"1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNl", true},         // 'l'
		{"1A1zP1eP5QGefi2DMPTfTL5", true},                    // too short (23)
		{"1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNaaa", true},       // too long (36)
		{"bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdb", true}, // 'b' not bech32
		{"bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdo", true}, // 'o'
		{"BC1QAR0SRRR7XFKVY5L643LYDNW9RE59GTZZWF5MDQ", true}, // uppercase
		{"bc1qar0srrr7xfkvy", true},                          // too short
	})
}
