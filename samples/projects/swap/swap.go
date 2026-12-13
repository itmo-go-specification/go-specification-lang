package notation

// swap exchanges the values pointed to by p and q.
/*@
assigns p, q;
ensures (*p == \old(*q)) && (*q == \old(*p));
*/
func swap(p *int, q *int) {
	save := *p
	*p = *q
	*q = save
}
