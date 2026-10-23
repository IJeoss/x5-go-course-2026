package homework

// PairInput соответствует объекту nums/target из условия контеста.
type PairInput struct {
	Nums   []int
	Target int
}

// longestPrefix возвращает самый длинный общий префикс строк.
func longestPrefix(words []string) string {
	if len(words) == 0 {
		return ""
	}
	prefix := []rune(words[0])
	for _, word := range words[1:] {
		curWord := []rune(word)

		i := 0
		for i < len(curWord) && i < len(prefix) && prefix[i] == curWord[i] {
			i++
		}

		prefix = prefix[:i]

		if len(prefix) == 0 {
			return ""
		}
	}
	return string(prefix)
}

// pairIndices возвращает индексы двух разных элементов по возрастанию.
func pairIndices(input PairInput) [2]int {
	complementToIndex := make(map[int]int, len(input.Nums))

	for i, num := range input.Nums {
		complementToIndex[input.Target-num] = i
	}

	for j, num := range input.Nums {
		if i, ok := complementToIndex[num]; ok && i != j {
			if i < j {
				return [2]int{i, j}
			}
			return [2]int{j, i}
		}
	}
	return [2]int{}
}

// hasDuplicate сообщает, встречается ли какое-либо значение повторно.
func hasDuplicate(nums []int) bool {
	was := make(map[int]struct{}, len(nums))

	for _, value := range nums {
		if _, ok := was[value]; ok {
			return true
		}
		was[value] = struct{}{}
	}
	return false
}

// compactSorted создаёт независимый слайс уникальных значений.
func compactSorted(nums []int) []int {
	if len(nums) == 0 {
		return nil
	}
	uniqNums := make([]int, 0, len(nums))
	uniqNums = append(uniqNums, nums[0])
	for _, value := range nums[1:] {
		if value != uniqNums[len(uniqNums)-1] {
			uniqNums = append(uniqNums, value)
		}
	}
	return uniqNums
}

// balancedBrackets проверяет пары и порядок закрытия скобок.
func balancedBrackets(text string) bool {
	stack := make([]byte, 0, len(text)) //тк используются лишь скобки, можно обойтись слайсом байтов, а не рун

	for _, runa := range text {
		if runa == '(' || runa == '{' || runa == '[' {
			stack = append(stack, byte(runa))
			continue
		}
		if len(stack) == 0 {
			return false
		}
		top := stack[len(stack)-1]
		isMatch := (runa == ')' && top == '(') || (runa == '}' && top == '{') || (runa == ']' && top == '[')

		if !isMatch {
			return false
		}
		stack = stack[:len(stack)-1]
	}
	return len(stack) == 0
}
