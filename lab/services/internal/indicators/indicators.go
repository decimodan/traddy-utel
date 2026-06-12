package indicators

// SMA calcula la media móvil simple de los últimos `period` valores.
// TODO (Ejercicio 2): verifica el cálculo con los tests en indicators_test.go.
func SMA(prices []float64, period int) float64 {
	if len(prices) < period || period <= 0 {
		return 0
	}
	slice := prices[len(prices)-period:]
	var sum float64
	for _, p := range slice {
		sum += p
	}
	return sum / float64(period)
}

// RSI calcula el Relative Strength Index con el periodo indicado.
// TODO (Ejercicio 2): experimenta con distintos periodos en el simulador.
func RSI(prices []float64, period int) float64 {
	if len(prices) < period+1 {
		return 50.0
	}
	var gains, losses float64
	for i := len(prices) - period; i < len(prices); i++ {
		change := prices[i] - prices[i-1]
		if change > 0 {
			gains += change
		} else {
			losses -= change
		}
	}
	if losses == 0 {
		return 100.0
	}
	rs := gains / losses
	return 100.0 - (100.0 / (1.0 + rs))
}

// ClassifySignal determina BUY/SELL/HOLD según RSI y cruce de medias.
func ClassifySignal(rsi, smaFast, smaSlow float64) (signalType string, confidence float64) {
	switch {
	case rsi < 30 && smaFast > smaSlow:
		signalType = "BUY"
		confidence = abs(50-rsi) / 50
	case rsi > 70 && smaFast < smaSlow:
		signalType = "SELL"
		confidence = abs(50-rsi) / 50
	default:
		signalType = "HOLD"
		confidence = 0
	}
	if confidence > 1 {
		confidence = 1
	}
	return signalType, confidence
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
