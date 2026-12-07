package warm;

public record Greeter(String name) {
    public String greet() {
        return "hello, " + name;
    }
}
