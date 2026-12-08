// vm/test.sh: compiled with kotlinc and run on the java layer's JDK.
data class Courier(val name: String, val phone: String?)

fun main() {
    val c = Courier("Ada", null)
    println("${c.name}: ${c.phone ?: "no phone"}")
}
