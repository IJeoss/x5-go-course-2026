package analytics

type Sale struct {
	Product          string //наименование
	Category         string //категория
	Quantity         int    //кол-во
	UnitPriceKopecks int64  //цена за единицу
	Cancelled        bool   //признак отмены
}

type Report struct {
	RevenueKopecks    int64            //общ. выручка
	UnitsSold         int              //сколько продано
	RevenueByCategory map[string]int64 //выручка по категориям
	TopProduct        string           //хит продаж
	InvalidSales      int              //кол-во невалидных
}

func AnalyzeSales(sales []Sale) Report {
	report := Report{RevenueByCategory: make(map[string]int64)}

	unitsByProduct := make(map[string]int)
	for _, sale := range sales {
		if sale.Cancelled {
			continue
		}

		isInvalid := sale.Category == "" || sale.Product == "" || sale.Quantity <= 0 || sale.UnitPriceKopecks <= 0
		if isInvalid {
			report.InvalidSales++
			continue
		}
		quantity := sale.Quantity
		revenue := int64(quantity) * sale.UnitPriceKopecks
		
		report.RevenueKopecks += revenue
		report.UnitsSold += quantity

		report.RevenueByCategory[sale.Category] += revenue
		unitsByProduct[sale.Product] += quantity
	}
	topUnits := -1

	for product, units := range unitsByProduct {
		if units > topUnits || (units == topUnits && product < report.TopProduct) {
			report.TopProduct = product
			topUnits = units
		}
	}
	return report
}
