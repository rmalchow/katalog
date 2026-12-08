#[derive(Debug, PartialEq)]
pub enum LabelError {
    Empty,
    BadDigit(char),
}

pub fn parse_barcode(s: &str) -> Result<Vec<u8>, LabelError> {
    if s.is_empty() {
        return Err(LabelError::Empty);
    }
    s.chars()
        .map(|c| c.to_digit(10).map(|d| d as u8).ok_or(LabelError::BadDigit(c)))
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_digits() {
        assert_eq!(parse_barcode("042"), Ok(vec![0, 4, 2]));
    }

    #[test]
    fn rejects_letters() {
        assert_eq!(parse_barcode("4x2"), Err(LabelError::BadDigit('x')));
    }
}
