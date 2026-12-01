package mfax

/*@
domain Lie {
  function lieF(i: Int): Int
  axiom lie { forall i: Int :: { lieF(i) } lieF(i) == 0 && lieF(i) == 1 }
  axiom lie2 { lieF(0) == 0 }
}
@*/

func G() int { return 1 }
