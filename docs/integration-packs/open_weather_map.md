# Open Weather Map PUL integration pack

Provider: `open_weather_map`  
Maturity: `L1_generic_rest`  
Operations: `3`

OpenWeatherMap provides comprehensive weather data including current conditions and 5-day/3-hour forecasts. The API delivers accurate weather information based on the proprietary OpenWeather Model. This integration uses the free API endpoints (Current Weather Data and 5-day/3-hour Forecast) which are available on the free plan with a limit of 1,000 calls per day.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.open_weather_map.current_and_forecast` | `read` | `L1_generic_rest` | `rest` |
| `api.open_weather_map.current_weather` | `read` | `L1_generic_rest` | `rest` |
| `api.open_weather_map.forecast` | `read` | `L1_generic_rest` | `rest` |
