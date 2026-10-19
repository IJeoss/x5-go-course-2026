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
	UnitsSold         int              //скок продано
	RevenueByCategory map[string]int64 //выручка по категориям
	TopProduct        string           //хит продаж
	InvalidSales      int              //кол-во невалидных
}

func AnalyzeSales(sales []Sale) Report {
	report := Report{RevenueByCategory: make(map[string]int64)}

	unitsByProduct := make(map[string]int)
	topUnits := -1
	for _, sale := range sales {
		if sale.Cancelled {
			continue
		}

		isInvalid := sale.Category == "" || sale.Product == "" || sale.Quantity <= 0 || sale.UnitPriceKopecks <= 0
		if isInvalid {
			report.InvalidSales++
			continue
		}

		revenue := int64(sale.Quantity) * sale.UnitPriceKopecks

		report.RevenueKopecks += revenue
		report.UnitsSold += sale.Quantity

		report.RevenueByCategory[sale.Category] += revenue
		unitsByProduct[sale.Product] += sale.Quantity

		currentUnits := unitsByProduct[sale.Product]
		if topUnits < currentUnits || (topUnits == currentUnits && sale.Product < report.TopProduct) {
			report.TopProduct = sale.Product
			topUnits = currentUnits
		}

	}
	return report
}
