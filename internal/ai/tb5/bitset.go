package tb5

type bitSet []uint64

func newBitSet(n int) bitSet { return make(bitSet, (n+63)/64) }

func (b bitSet) set(i int) {
	if i >= 0 && i/64 < len(b) {
		b[i/64] |= 1 << uint(i%64)
	}
}

func (b bitSet) get(i int) bool {
	return i >= 0 && i/64 < len(b) && b[i/64]&(1<<uint(i%64)) != 0
}
